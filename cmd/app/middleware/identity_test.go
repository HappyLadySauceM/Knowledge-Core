package middleware

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"github.com/redis/go-redis/v9"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/gin-gonic/gin"
)

type authStub struct {
	token              string
	mustChangePassword bool
}

func (a authStub) Authenticate(_ context.Context, token string) (identity.User, identity.Session, error) {
	if token != a.token {
		return identity.User{}, identity.Session{}, errors.New("invalid session")
	}
	sum := sha256.Sum256([]byte("csrf-value"))
	return identity.User{ID: "user-id", Email: "user@example.com", MustChangePassword: a.mustChangePassword}, identity.Session{ID: "session-id", CSRFHash: hex.EncodeToString(sum[:])}, nil
}
func (authStub) VerifyCSRF(session identity.Session, token string) bool {
	sum := sha256.Sum256([]byte(token))
	return session.CSRFHash == hex.EncodeToString(sum[:])
}

func TestIdentityAuthAndOriginBoundCSRF(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	service := authStub{token: "opaque-session"}
	engine.POST("/private", IdentityAuth(service), SameOriginCSRF("https://knowledge.example.com"), func(c *gin.Context) { common.Success(c, nil) })
	request := httptest.NewRequest(http.MethodPost, "/private", nil)
	request.Header.Set("Origin", "https://attacker.example")
	request.AddCookie(&http.Cookie{Name: SessionCookie, Value: service.token})
	request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf-value"})
	request.Header.Set("X-CSRF-Token", "csrf-value")
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("cross-origin request status = %d", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/private", nil)
	request.Header.Set("Origin", "https://knowledge.example.com")
	request.AddCookie(&http.Cookie{Name: SessionCookie, Value: service.token})
	request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf-value"})
	request.Header.Set("X-CSRF-Token", "csrf-value")
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("valid authenticated request status = %d, body=%s", response.Code, response.Body.String())
	}
	request = httptest.NewRequest(http.MethodPost, "/private", nil)
	request.Header.Set("Origin", "https://knowledge.example.com")
	request.AddCookie(&http.Cookie{Name: SessionCookie, Value: service.token})
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF token status = %d", response.Code)
	}
}

// TestIdentityAuthEnforcesForcedPasswordChange protects the pre-change endpoint whitelist.
// TestIdentityAuthEnforcesForcedPasswordChange 保护强制改密前的端点白名单。
func TestIdentityAuthEnforcesForcedPasswordChange(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := authStub{token: "opaque-session", mustChangePassword: true}
	engine := gin.New()
	engine.POST("/api/v1/organizations/org/tasks", IdentityAuth(service), func(c *gin.Context) { common.Success(c, nil) })
	engine.GET("/api/v1/users/me", IdentityAuth(service), func(c *gin.Context) { common.Success(c, nil) })
	engine.POST("/api/v1/users/me/password", IdentityAuth(service), func(c *gin.Context) { common.Success(c, nil) })
	engine.POST("/api/v1/auth/logout", IdentityAuth(service), func(c *gin.Context) { common.Success(c, nil) })
	request := func(method, path string) int {
		r := httptest.NewRequest(method, path, nil)
		r.AddCookie(&http.Cookie{Name: SessionCookie, Value: service.token})
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, r)
		return response.Code
	}
	if code := request(http.MethodPost, "/api/v1/organizations/org/tasks"); code != http.StatusForbidden {
		t.Fatal("forced password change did not block a business endpoint", code)
	}
	for _, probe := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/users/me"},
		{http.MethodPost, "/api/v1/users/me/password"},
		{http.MethodPost, "/api/v1/auth/logout"},
	} {
		if code := request(probe.method, probe.path); code != http.StatusOK {
			t.Fatal("forced password change blocked an allowed endpoint", probe.path, code)
		}
	}
}

func TestWildcardOriginKeepsDoubleSubmitToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.POST("/", SameOriginCSRF("*"), func(c *gin.Context) { c.Status(204) })
	request := httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Origin", "http://localhost:3000")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf"})
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatal("wildcard origin rejected a valid token", response.Code)
	}
	request = httptest.NewRequest(http.MethodPost, "/", nil)
	request.Header.Set("Origin", "https://attacker.example")
	request.Header.Set("X-CSRF-Token", "mismatch")
	request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf"})
	response = httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != http.StatusForbidden {
		t.Fatal("wildcard origin accepted a mismatched token", response.Code)
	}
}

func TestNoStorePreventsCachingAndReferrerDisclosure(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(NoStore())
	engine.GET("/auth", func(c *gin.Context) { c.Status(http.StatusNoContent) })
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/auth?token=secret", nil))
	if response.Header().Get("Cache-Control") != "no-store, private" {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}
	if response.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("Referrer-Policy = %q", response.Header().Get("Referrer-Policy"))
	}
}

func TestCSRFRejectsUnexpectedPrincipalType(t *testing.T) {
	engine := gin.New()
	engine.POST("/", func(c *gin.Context) { c.Set(PrincipalKey, "unexpected") }, SameOriginCSRF("https://example.com"), func(c *gin.Context) { t.Fatal("invalid principal reached handler") })
	request := httptest.NewRequest("POST", "/", nil)
	request.Header.Set("Origin", "https://example.com")
	request.Header.Set("X-CSRF-Token", "csrf")
	request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf"})
	response := httptest.NewRecorder()
	engine.ServeHTTP(response, request)
	if response.Code != 403 {
		t.Fatal(response.Code)
	}
}

func TestIdentityLimiterRejectsMalformedBodyBeforeRedis(t *testing.T) {
	cache := redis.NewClient(&redis.Options{Addr: "127.0.0.1:0"})
	defer cache.Close()
	for _, test := range []struct {
		body   string
		status int
	}{{`{`, 400}, {`{"email":"` + strings.Repeat("x", int(common.IdentityBodyLimit)) + `"}`, 413}} {
		engine := gin.New()
		engine.POST("/", RateLimitIdentity(ephemeral.NewRedis(cache), "body-test", 1, 1, time.Minute, time.Minute, 0), func(c *gin.Context) { t.Fatal("invalid body reached handler") })
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, httptest.NewRequest("POST", "/", strings.NewReader(test.body)))
		if response.Code != test.status {
			t.Fatalf("body status %d want %d", response.Code, test.status)
		}
	}
}
func TestAnonymousCSRFAndSessionBinding(t *testing.T) {
	for _, authenticated := range []bool{false, true} {
		engine := gin.New()
		engine.POST("/", func(c *gin.Context) {
			if authenticated {
				c.Set(PrincipalKey, Principal{CSRFHash: strings.Repeat("0", 64)})
			}
		}, SameOriginCSRF("https://example.com"), func(c *gin.Context) { c.Status(204) })
		request := httptest.NewRequest("POST", "/", nil)
		request.Header.Set("Origin", "https://example.com")
		request.Header.Set("X-CSRF-Token", "csrf")
		request.AddCookie(&http.Cookie{Name: CSRFCookie, Value: "csrf"})
		response := httptest.NewRecorder()
		engine.ServeHTTP(response, request)
		want := 204
		if authenticated {
			want = 403
		}
		if response.Code != want {
			t.Fatal("CSRF session binding", response.Code)
		}
	}
}

// TestRateLimitIdentityCountsIdentifierAccounts proves login requests carrying the identifier
// field are still bounded per account, not only per source IP.
// TestRateLimitIdentityCountsIdentifierAccounts 证明携带 identifier 字段的登录请求仍受
// 账号维度限流约束，而不只是按来源 IP 限制。
func TestRateLimitIdentityCountsIdentifierAccounts(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, body := range []string{`{"identifier":"user@example.com"}`, `{"email":"user@example.com"}`} {
		store := ephemeral.NewMemory(64)
		defer store.Close()
		engine := gin.New()
		engine.POST("/", RateLimitIdentity(store, "identifier-test", 100, 1, time.Minute, time.Minute, 0), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		first := httptest.NewRecorder()
		engine.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		if first.Code != http.StatusNoContent {
			t.Fatalf("first request rejected for %s: %d", body, first.Code)
		}
		second := httptest.NewRecorder()
		engine.ServeHTTP(second, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
		if second.Code != http.StatusTooManyRequests {
			t.Fatalf("second account attempt was not counted for %s: %d", body, second.Code)
		}
		// A different account from the same source IP keeps its own budget.
		// 同一来源 IP 的不同账号保持独立额度。
		other := `{"identifier":"other@example.com"}`
		if body == `{"email":"user@example.com"}` {
			other = `{"email":"other@example.com"}`
		}
		third := httptest.NewRecorder()
		engine.ServeHTTP(third, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(other)))
		if third.Code != http.StatusNoContent {
			t.Fatalf("other account was throttled by the first account's budget for %s: %d", body, third.Code)
		}
	}
}
