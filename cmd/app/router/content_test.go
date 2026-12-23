package router

import (
	"context"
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

func TestContentOwnerAndVersionHTTPContracts(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "core.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	owner, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.Identity.Login(context.Background(), identity.LoginCommand{Identifier: "owner@example.com", Password: "Long!LocalOwner97"})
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
	base := "/api/v1/admin/articles/" + post.ID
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
	sitePath := "/api/v1/admin/site"
	for _, bad := range []string{`{"ga_enabled":true}`, `{"measurement_id":"<script>"}`, `{"same_as":["javascript:alert(1)"]}`, `{"google_verification":"<meta>"}`, `{"title_template":"{unknown}"}`} {
		if r := call("PUT", sitePath, `{"title":"KnowledgeCore","expected_version":1,"discovery":`+bad+`}`); r.Code != 400 {
			t.Fatal(r.Body)
		}
	}
	settings := `{"title":"KnowledgeCore","expected_version":1,"discovery":{"ga_enabled":true,"measurement_id":"G-KCTEST2026","geo_enabled":true,"no_index":true}}`
	if r := call("PUT", sitePath, settings); r.Code != 200 {
		t.Fatal(r.Body)
	}
	if r := call("PUT", sitePath, settings); r.Code != 409 {
		t.Fatal(r.Body)
	}
	if r := call("PUT", sitePath, `{"title":"KnowledgeCore","expected_version":2}`); r.Code != 200 {
		t.Fatal(r.Body)
	}
	if r := call("GET", sitePath, ""); !strings.Contains(r.Body.String(), "G-KCTEST2026") {
		t.Fatal(r.Body)
	}
	if r := call("GET", base+"/revisions?limit=101", ""); r.Code != 400 {
		t.Fatal("invalid history pagination", r.Code)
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
