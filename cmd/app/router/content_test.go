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
	ai "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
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

func TestPublicChatRecommendation(t *testing.T) {
	ctx := t.Context()
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "chat.db")
	service, err := svc.NewServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	routes, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	article := content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "Go 入门", Slug: "go-guide", Body: "公开示例", Visibility: "private"}
	post, err := service.Content.Create(ctx, article)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.Content.Publish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: post.ID, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	article.ID, article.ExpectedRevision, article.Body = post.ID, 1, "私人草稿"
	if _, err = service.Content.Revise(ctx, article); err != nil {
		t.Fatal(err)
	}
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(data), `"stream":true`) || !strings.Contains(string(data), `"model":"group/hy4-flash"`) {
			t.Error("chat and connection test must use the configured streaming model")
		}
		if !strings.Contains(string(data), "Reply OK") && !strings.Contains(string(data), "公开示例") || strings.Contains(string(data), "私人草稿") || r.Header.Get("Authorization") != "Bearer fixture-key" {
			t.Error("unexpected model input")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"delta\":{\"content\":\"推荐 [1]\"},\"finish_reason\":\"stop\"}]}\n\n")
	}))
	defer model.Close()
	view, err := service.AI.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	view.URL, view.Chat, view.ChatModel = model.URL+"/v1", true, "group/hy4-flash"
	if err = service.AI.Save(ctx, ai.Input{Settings: view.Settings, Key: "fixture-key"}); err != nil {
		t.Fatal(err)
	}
	saved, err := service.AI.Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = service.AI.Test(ctx, ai.Input{Settings: saved.Settings}); err != nil {
		t.Fatal(err)
	}
	ask := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/api/v1/blog/ai/chat", strings.NewReader(`{"Question":"推荐几篇关于 Go 的文章","History":[]}`))
		req.Header.Set("Origin", cfg.Identity.WebBaseURL)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", "fixture-token")
		req.AddCookie(&http.Cookie{Name: middleware.CSRFCookie, Value: "fixture-token"})
		rec := httptest.NewRecorder()
		routes.Engine.ServeHTTP(rec, req)
		return rec
	}
	rec := ask()
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"text":"推荐 [1]"`) || !strings.Contains(rec.Body.String(), `"sources":[{"Title":"Go 入门","Slug":"go-guide"}]`) {
		t.Fatal(rec.Code, rec.Body)
	}
	model.Close()
	rec = ask()
	if rec.Code != 503 || strings.Contains(rec.Body.String(), model.URL) || strings.Contains(rec.Body.String(), "fixture-key") {
		t.Fatal("unexpected public failure", rec.Code)
	}
	calls, err := service.AI.Calls(ctx, 0, 0)
	if err != nil || len(calls) != 3 {
		t.Fatal("unexpected call count", len(calls), err)
	}
	for _, call := range calls {
		if call.Kind == "chat" && strings.Contains(call.Failure, "连接失败") {
			return
		}
	}
	t.Fatal("missing network diagnosis")
}
