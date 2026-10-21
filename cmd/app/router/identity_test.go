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
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
)

// TestDefaultIdentityHTTPWorkflow covers real SQLite/Argon2 authentication, CSRF, cancellation and revocation through HTTP.
// TestDefaultIdentityHTTPWorkflow 经 HTTP 验证真实 SQLite/Argon2 认证、CSRF、取消和撤销。
func TestDefaultIdentityHTTPWorkflow(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "identity.db")
	service, err := svc.NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer service.Close()
	if _, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}); err != nil {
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
