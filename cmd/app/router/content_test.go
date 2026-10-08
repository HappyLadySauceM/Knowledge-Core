package router

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

// TestPublicPagePaginationRequiresAnActualNextRow avoids empty trailing pages and offset overflow.
// TestPublicPagePaginationRequiresAnActualNextRow 避免空白尾页及偏移量溢出。
func TestPublicPagePaginationRequiresAnActualNextRow(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "pages.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	ctx := context.Background()
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	routes, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 21; i++ {
		article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: fmt.Sprintf("Page %d", i), Slug: fmt.Sprintf("page-%d", i), Body: "body", Visibility: "private"})
		if err != nil {
			t.Fatal(err)
		}
		if err := service.Content.Publish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: 1}); err != nil {
			t.Fatal(err)
		}
		if i == 19 || i == 20 {
			response := httptest.NewRecorder()
			routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/?q=Page", nil))
			hasNext := strings.Contains(response.Body.String(), "下一页")
			if response.Code != 200 || hasNext != (i == 20) {
				t.Fatalf("count=%d status=%d next=%v", i+1, response.Code, hasNext)
			}
		}
	}
	response := httptest.NewRecorder()
	routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/?offset="+fmt.Sprint(int(^uint(0)>>1)), nil))
	if response.Code != 400 {
		t.Fatal("overflowing next offset accepted", response.Code)
	}
}

func TestPublishedPagesRejectActiveMarkdownAndHideDrafts(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "core.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	owner, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	post, err := service.Content.Create(context.Background(), content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "<script>title()</script>", Slug: "safe", Body: "<script>alert('unsafe')</script>\n\n[link](javascript:alert(1))\n\n## Safe heading", Visibility: "private"})
	if err != nil {
		t.Fatal(err)
	}
	routes, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/posts/safe", nil))
	if response.Code != 404 {
		t.Fatal("unpublished draft exposed", response.Code)
	}
	if err = service.Content.Publish(context.Background(), content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: post.ID, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	response = httptest.NewRecorder()
	routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/posts/safe", nil))
	body := response.Body.String()
	if response.Code != 200 || !strings.Contains(body, "Safe heading") || strings.Contains(body, "<script>") || strings.Contains(body, "javascript:") {
		t.Fatal(response.Code, body)
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Fatal("page CSP missing")
	}
	response = httptest.NewRecorder()
	routes.Engine.ServeHTTP(response, httptest.NewRequest("GET", "/static/app.js", nil))
	if response.Code != 200 || !strings.Contains(response.Header().Get("Content-Type"), "javascript") {
		t.Fatal("browser assets unavailable", response.Code)
	}
}

func TestContentReviewAndVersionHTTPContracts(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "core.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	owner, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.Identity.Login(context.Background(), identity.LoginCommand{Email: "owner@example.com", Password: "Long!LocalOwner97"})
	if err != nil {
		t.Fatal(err)
	}
	routes, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	post, err := service.Content.Create(context.Background(), content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "HTTP", Slug: "http", Visibility: "private"})
	if err != nil {
		t.Fatal(err)
	}
	p, err := service.Content.Propose(context.Background(), content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: post.ID, Title: "Candidate", Body: "candidate", BaseRevision: 1})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/organizations/" + owner.OrganizationID + "/articles/" + post.ID
	call := func(method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Origin", cfg.Identity.WebBaseURL)
		req.Header.Set("X-CSRF-Token", auth.CSRFToken)
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: middleware.SessionCookie, Value: auth.SessionToken})
		req.AddCookie(&http.Cookie{Name: middleware.CSRFCookie, Value: auth.CSRFToken})
		response := httptest.NewRecorder()
		routes.Engine.ServeHTTP(response, req)
		return response
	}
	if r := call("POST", base+"/proposals/"+p.ID+"/reject", `{"reason":" "}`); r.Code != 400 {
		t.Fatal("missing reason not rejected", r.Code)
	}
	if r := call("POST", base+"/proposals/"+p.ID+"/reject", `{"reason":"needs revision"}`); r.Code != 200 {
		t.Fatal(r.Code, r.Body.String())
	}
	response := call("GET", base+"/proposals?offset=0&limit=1", "")
	var envelope struct {
		Data []struct {
			Status, ReviewedBy, Reason string
			ReviewedAt                 string `json:"reviewed_at"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil || response.Code != 200 || len(envelope.Data) != 1 || envelope.Data[0].ReviewedAt == "" {
		t.Fatal("review metadata not exposed", err)
	}
	if r := call("GET", base+"/revisions?limit=101", ""); r.Code != 400 {
		t.Fatal("invalid history pagination", r.Code)
	}
	if r := call("POST", base+"/proposals/"+p.ID+"/accept", `{}`); r.Code != 409 {
		t.Fatal("consumed proposal accepted", r.Code)
	}
	if r := call("POST", base+"/unpublish", `{}`); r.Code != 400 {
		t.Fatal("withdrawal without version", r.Code)
	}
	if r := call("DELETE", base, `{"expected_version":999}`); r.Code != 409 {
		t.Fatal("stale deletion accepted", r.Code)
	}
	if r := call("DELETE", base, fmt.Sprintf(`{"expected_version":%d}`, post.Version)); r.Code != 200 {
		t.Fatal("versioned deletion failed", r.Code, r.Body.String())
	}
}
