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
	"slices"
	"strings"
	"testing"
	"time"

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
	t.Run("term actions", func(t *testing.T) {
		const path = "/api/v1/admin/terms/tags/notes"
		for _, step := range []struct{ method, body string }{
			{"POST", `{"name":"Notes"}`},
			{"PATCH", `{"name":"Edited","priority":1}`},
		} {
			if rec := call(step.method, path, step.body); rec.Code != 200 {
				t.Fatal(step.method, rec.Code, rec.Body)
			}
		}
		rec := call("GET", "/api/v1/blog/terms", "")
		if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"slug":"notes"`) || !strings.Contains(rec.Body.String(), `"name":"Edited"`) {
			t.Fatal(rec.Code, rec.Body)
		}
		if rec = call("DELETE", path, ""); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		if rec = call("GET", "/api/v1/blog/terms", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), `"slug":"notes"`) {
			t.Fatal(rec.Code, rec.Body)
		}
	})
	t.Run("comment contract", func(t *testing.T) {
		article, err := service.Content.Create(context.Background(), content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "Discussion", Slug: "discussion", Visibility: "private"})
		if err != nil {
			t.Fatal(err)
		}
		if rec := call("POST", "/api/v1/admin/articles/"+article.ID+"/publish", `{"expected_revision":1}`); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		const path = "/api/v1/blog/articles/discussion/comments"
		if rec := call("POST", path, `{"nickname":"other","body":"hello"}`); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		rec := call("GET", "/api/v1/admin/comments?page=1&status=pending", "")
		var page struct {
			Data struct {
				Rows  []map[string]any `json:"rows"`
				Total int              `json:"total"`
			}
		}
		if err = json.Unmarshal(rec.Body.Bytes(), &page); err != nil || rec.Code != 200 || page.Data.Total != 1 || len(page.Data.Rows) != 1 {
			t.Fatal(err, rec.Body)
		}
		row := page.Data.Rows[0]
		id, ok := row["id"].(string)
		if !ok || row["nickname"] != "Owner" || row["body"] != "hello" || row["title"] != "Discussion" || row["status"] != "pending" {
			t.Fatal(row)
		}
		if rec = call("PATCH", "/api/v1/admin/comments/"+id, `{"status":"approved","reply":"thanks"}`); rec.Code != 200 {
			t.Fatal(rec.Code, rec.Body)
		}
		rec = call("GET", path, "")
		var public struct{ Data []map[string]any }
		if err = json.Unmarshal(rec.Body.Bytes(), &public); err != nil || rec.Code != 200 || len(public.Data) != 1 || public.Data[0]["reply"] != "thanks" || public.Data[0]["status"] != "approved" || strings.Contains(rec.Body.String(), owner.UserID) {
			t.Fatal(err, rec.Body)
		}
	})
	sitePath := "/api/v1/admin/site"
	for _, bad := range []string{`{"ga_enabled":true}`, `{"measurement_id":"<script>"}`, `{"same_as":["javascript:alert(1)"]}`, `{"google_verification":"<meta>"}`, `{"title_template":"{unknown}"}`} {
		if r := call("PUT", sitePath, `{"title":"KnowledgeCore","expected_version":1,"discovery":`+bad+`}`); r.Code != 400 {
			t.Fatal(r.Body)
		}
	}
	if r := call("PUT", sitePath, `{"title":"KnowledgeCore","expected_version":1,"sidebar":[{"type":"links","id":"x","links":[{"label":"bad","url":"javascript:alert(1)"}]}]}`); r.Code != 400 {
		t.Fatal(r.Body)
	}
	if r := call("GET", "/api/v1/blog/site", ""); !strings.Contains(r.Body.String(), `"home_animations":true`) {
		t.Fatal(r.Body)
	}
	settings := `{"title":"KnowledgeCore","expected_version":1,"home_animations":false,"sidebar":[{"id":"x","type":"markdown","markdown":"visible-card"},{"id":"y","type":"markdown","disabled":true,"markdown":"hidden-card"}],"discovery":{"ga_enabled":true,"measurement_id":"G-KCTEST2026","geo_enabled":true,"no_index":true}}`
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
	if r := call("GET", sitePath, ""); !strings.Contains(r.Body.String(), "hidden-card") {
		t.Fatal(r.Body)
	}
	if r := call("GET", "/api/v1/blog/site", ""); strings.Contains(r.Body.String(), "hidden-card") || !strings.Contains(r.Body.String(), "visible-card") || !strings.Contains(r.Body.String(), `"home_animations":false`) {
		t.Fatal(r.Body)
	}
	if r := call("PUT", sitePath, `{"title":"KnowledgeCore","expected_version":3,"home_animations":true,"sidebar":[]}`); r.Code != 200 {
		t.Fatal(r.Body)
	}
	if r := call("GET", "/api/v1/blog/site", ""); !strings.Contains(r.Body.String(), `"sidebar":[]`) || !strings.Contains(r.Body.String(), `"home_animations":true`) {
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
	if !slices.ContainsFunc(calls, func(c ai.Call) bool { return c.Kind == "chat" && strings.Contains(c.Failure, "TCP 连接失败") }) {
		t.Fatal("missing TCP diagnosis")
	}
	for _, tc := range []struct {
		status       int
		body, reason string
	}{
		{302, "", "HTTP 302 · 上游重定向，未跟随"},
		{401, "", "HTTP 401 · 模型服务认证或授权失败"},
		{404, "", "HTTP 404 · 模型接口或模型不存在"},
		{422, "", "HTTP 422 · 模型请求参数无效"},
		{429, "", "HTTP 429 · 模型服务限流"},
		{502, "", "HTTP 502 · 上游网关错误"},
		{503, "", "HTTP 503 · 上游服务不可用"},
		{504, "", "HTTP 504 · 模型请求超时"},
		{529, "", "HTTP 529 · 上游返回异常状态"},
		{200, `data: {"error":{"message":"fixture-key private.invalid"}}`, "上游 SSE 返回错误事件"},
		{200, "data: {\"choices\":[{\"delta\":{\"content\":\"片段\"}}]}\n\ndata: fixture-key private.invalid", "SSE 数据帧格式错误"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				if tc.status == 302 {
					w.Header().Set("Location", "/private/fixture-key")
				}
				w.WriteHeader(tc.status)
				if tc.status != 200 {
					io.WriteString(w, "fixture-key private.invalid")
					return
				}
				io.WriteString(w, tc.body)
			}))
			defer upstream.Close()
			current, err := service.AI.Config(ctx)
			if err != nil {
				t.Fatal(err)
			}
			current.URL = upstream.URL + "/private"
			if err := service.AI.Save(ctx, ai.Input{Settings: current.Settings, Key: "fixture-key"}); err != nil {
				t.Fatal(err)
			}
			rec := ask()
			body := rec.Body.String()
			if strings.Contains(body, tc.reason) || strings.Contains(body, "fixture-key") || strings.Contains(body, "private") || strings.Contains(body, upstream.URL) {
				t.Fatal("diagnostic leaked into public response")
			}
			if strings.Contains(tc.body, "片段") {
				if rec.Code != 200 || !strings.Contains(body, "片段") || !strings.Contains(body, "回答中断，请重试") {
					t.Fatal("missing public interruption notice")
				}
			} else if rec.Code != 503 || !strings.Contains(body, "站内问答暂时不可用") {
				t.Fatal("missing public failure notice", rec.Code)
			}
			report, err := service.AI.ReportCalls(ctx, 0, 0, time.Now().Unix()+1, ai.Filter{Source: "AI", Operation: "chat", Failure: tc.reason}, nil)
			if err != nil || len(report.Rows) != 1 || report.Rows[0].Failure != tc.reason || report.Failures[tc.reason] != 1 {
				t.Fatal("unexpected monitoring diagnosis", err)
			}
		})
	}
}
