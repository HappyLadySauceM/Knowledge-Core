package router

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

// TestDefaultIdentityHTTPWorkflow covers real SQLite/Argon2 authentication, CSRF, cancellation and revocation through HTTP.
// TestDefaultIdentityHTTPWorkflow 经 HTTP 验证真实 SQLite/Argon2 认证、CSRF、取消和撤销。
func TestDefaultIdentityHTTPWorkflow(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_UPDATE_CHECK", "false")
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "identity.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	owner, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	router, err := New(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), service)
	if err != nil {
		t.Fatal(err)
	}
	call := func(ctx context.Context, method, path, body, token, origin string, cookies []*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body)).WithContext(ctx)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", origin)
		req.Header.Set("X-CSRF-Token", token)
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.Engine.ServeHTTP(response, req)
		return response
	}
	csrf := call(context.Background(), "GET", "/api/v1/auth/csrf", "", "", "", nil)
	var result struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := json.Unmarshal(csrf.Body.Bytes(), &result); err != nil || csrf.Code != 200 || result.Data.Token == "" {
		t.Fatal("CSRF bootstrap failed", err)
	}
	checkLifetime := func(t *testing.T, cookies []*http.Cookie) {
		t.Helper()
		const month = 30 * 24 * 60 * 60
		for _, name := range []string{middleware.SessionCookie, middleware.CSRFCookie} {
			age := 0
			for _, cookie := range cookies {
				if cookie.Name == name {
					age = cookie.MaxAge
				}
			}
			if age < month-5 || age > month {
				t.Errorf("%s lifetime = %d seconds, want 30 days", name, age)
			}
		}
	}
	t.Run("reader", func(t *testing.T) {
		request := func(method, path, body, token string, cookies []*http.Cookie, want int) *httptest.ResponseRecorder {
			t.Helper()
			response := call(context.Background(), method, "/api/v1/"+path, body, token, cfg.Identity.WebBaseURL, cookies)
			if response.Code != want {
				t.Fatalf("%s %s: got %d want %d: %s", method, path, response.Code, want, response.Body)
			}
			return response
		}
		register := `{"username":"reader01","email":"reader01@example.com","password":"Read!articles98"}`
		for _, status := range []int{201, 409} {
			request("POST", "auth/register", register, result.Data.Token, csrf.Result().Cookies(), status)
		}
		ctx := context.Background()
		site, err := service.Content.Site(ctx)
		if err != nil || site.Title != "KnowledgeCore" {
			t.Fatal(err, site.Title)
		}
		site.RegistrationClosed = true
		if err := service.Content.SaveSite(ctx, owner.UserID, owner.OrganizationID, site); err != nil {
			t.Fatal(err)
		}
		request("POST", "auth/register", register, result.Data.Token, csrf.Result().Cookies(), 403)
		article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "读者", Body: "正文", Slug: "reader-post"})
		if err != nil {
			t.Fatal(err)
		}
		if err = service.Content.Publish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: article.Revision}); err != nil {
			t.Fatal(err)
		}
		for _, id := range []string{"reader01", "reader01@example.com"} {
			login := request("POST", "auth/login", `{"identifier":"`+id+`","password":"Read!articles98"}`, result.Data.Token, csrf.Result().Cookies(), 200)
			cookies := login.Result().Cookies()
			checkLifetime(t, cookies)
			var token string
			for _, cookie := range cookies {
				if cookie.Name == middleware.CSRFCookie {
					token = cookie.Value
				}
			}
			for _, path := range []string{"admin/settings/mail", "admin/settings/auth", "admin/security/policy", "admin/security/events"} {
				request("GET", path, "", "", cookies, 403)
			}
			request("GET", "admin/updates", "", "", cookies, 403)
			request("GET", "admin/updates/jobs/job", "", "", cookies, 403)
			request("POST", "admin/updates/install", "{}", token, cookies, 403)
			request("PATCH", "users/me", `{"display_name":"小读者"}`, token, cookies, 200)
			me := request("GET", "users/me", "", "", cookies, 200)
			if !strings.Contains(me.Body.String(), `"is_owner":false`) || !strings.Contains(me.Body.String(), "小读者") {
				t.Fatal(me.Body)
			}
			if id == "reader01" {
				request("POST", "blog/articles/reader-post/comments", `{"nickname":"伪造昵称","body":"留言测试"}`, token, cookies, 200)
				var count int64
				if err := service.DB.Table("content_comments").Joins("JOIN users ON users.id=content_comments.author_id").Where("users.username=? AND content_comments.nickname=? AND content_comments.status=? AND users.email_verified_at IS NULL", id, "小读者", "pending").Count(&count).Error; err != nil || count != 1 {
					t.Fatal("comment identity", err, count)
				}
				request("PUT", "users/me/profile", `{"version":1,"info":{"bio_visibility":"private","website":"https://example.org","website_name":"小站","website_visibility":"public","links":[]}}`, token, cookies, 200)
				var commentID string
				if err := service.DB.Table("content_comments").Select("id").Where("nickname=?", "小读者").Row().Scan(&commentID); err != nil {
					t.Fatal(err)
				}
				if err := service.Content.Moderate(ctx, commentID, "approved", "谢谢"); err != nil {
					t.Fatal(err)
				}
				comments := request("GET", "blog/articles/reader-post/comments", "", "", nil, 200).Body.String()
				if !strings.Contains(comments, "小站") || !strings.Contains(comments, "https://example.org") || strings.Contains(comments, "author_id") || strings.Contains(comments, "reader01@") {
					t.Fatal(comments)
				}

			}
			request("GET", "admin/articles", "", "", cookies, 403)
			request("POST", "auth/logout", "", token, cookies, 200)
		}
		for i := 0; i < 6; i++ {
			identifier := []string{"reader01", "reader01@example.com"}[i%2]
			want := 401
			if i >= 4 {
				want = 429
			}
			retry := request("POST", "auth/login", `{"identifier":"`+identifier+`","password":"incorrect"}`, result.Data.Token, csrf.Result().Cookies(), want)
			if want == 429 && retry.Header().Get("Retry-After") == "" {
				t.Fatal("missing retry interval")
			}
		}
	})
	body := `{"identifier":"owner@example.com","password":"Long!LocalOwner97"}`
	for _, test := range []struct {
		token, origin string
		expected      int
	}{
		{"", cfg.Identity.WebBaseURL, 403}, {result.Data.Token, "https://other.example", 403},
	} {
		response := call(context.Background(), "POST", "/api/v1/auth/login", body, test.token, test.origin, csrf.Result().Cookies())
		if response.Code != test.expected || len(response.Result().Cookies()) != 0 {
			t.Fatal("unsafe login admitted or set cookies", response.Code)
		}
	}
	invalid := call(context.Background(), "POST", "/api/v1/auth/login", `{"identifier":"owner@example.com","password":"incorrect"}`, result.Data.Token, cfg.Identity.WebBaseURL, csrf.Result().Cookies())
	if invalid.Code != 401 || len(invalid.Result().Cookies()) != 0 {
		t.Fatal("invalid credentials set authentication cookies", invalid.Code)
	}
	login := call(context.Background(), "POST", "/api/v1/auth/login", body, result.Data.Token, cfg.Identity.WebBaseURL, csrf.Result().Cookies())
	if login.Code != 200 {
		t.Fatal("login failed", login.Code, login.Body.String())
	}
	cookies := login.Result().Cookies()
	checkLifetime(t, cookies)
	csrfToken := ""
	for _, cookie := range cookies {
		if cookie.Name == middleware.CSRFCookie {
			csrfToken = cookie.Value
		}
		if cookie.Name == middleware.SessionCookie && strings.Contains(login.Body.String(), cookie.Value) {
			t.Fatal("session credential leaked in JSON")
		}
	}
	if csrfToken == "" {
		t.Fatal("authenticated CSRF cookie missing")
	}
	for _, tc := range []struct {
		method, token string
		want          int
	}{{"GET", "", 200}, {"POST", "", 403}, {"POST", csrfToken, 200}} {
		path := "/api/v1/admin/updates"
		if tc.method == "POST" {
			path += "/check"
		}
		response := call(context.Background(), tc.method, path, "", tc.token, cfg.Identity.WebBaseURL, cookies)
		if response.Code != tc.want || (tc.want == 200 && !strings.Contains(response.Body.String(), `"state":"disabled"`)) {
			t.Fatalf("%s %d %s", path, response.Code, response.Body)
		}
	}
	for _, tc := range []struct {
		token, body string
		want        int
	}{
		{"", "{}", 403}, {csrfToken, `{"url":"https://example.org"}`, 400}, {csrfToken, `{"version":"v2.0.0","manifest_sha256":"stale"}`, 409},
	} {
		response := call(t.Context(), "POST", "/api/v1/admin/updates/install", tc.body, tc.token, cfg.Identity.WebBaseURL, cookies)
		if response.Code != tc.want {
			t.Fatalf("install: %d %s", response.Code, response.Body)
		}
	}
	for _, path := range []string{"/api/v1/users/me", "/api/v1/auth/csrf"} {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if response := call(ctx, "GET", path, "", "", "", cookies); response.Code != 408 {
			t.Fatal("cancellation category lost", path, response.Code)
		}
		ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		if response := call(ctx, "GET", path, "", "", "", cookies); response.Code != 504 {
			t.Fatal("deadline category lost", path, response.Code)
		}
		cancel()
	}
	if response := call(context.Background(), "POST", "/api/v1/auth/logout", "", result.Data.Token, cfg.Identity.WebBaseURL, cookies); response.Code != 403 {
		t.Fatal("old anonymous CSRF accepted", response.Code)
	}
	if response := call(context.Background(), "GET", "/api/v1/users/me", "", "", "", cookies); response.Code != 200 {
		t.Fatal("failed logout changed session", response.Code)
	}
	logout := call(context.Background(), "POST", "/api/v1/auth/logout", "", csrfToken, cfg.Identity.WebBaseURL, cookies)
	if logout.Code != 200 {
		t.Fatal("logout failed", logout.Code)
	}
	if len(logout.Result().Cookies()) != 2 {
		t.Fatal("logout did not clear both authentication cookies")
	}
	for _, cookie := range logout.Result().Cookies() {
		if cookie.MaxAge >= 0 {
			t.Fatal("logout did not expire cookie")
		}
	}
	if response := call(context.Background(), "GET", "/api/v1/users/me", "", "", "", cookies); response.Code != 401 {
		t.Fatal("revoked session accepted", response.Code)
	}
}
