package router

import (
	"context"
	"io"
	"log/slog"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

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
