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

type authStub struct{ token string }

func (a authStub) Authenticate(_ context.Context, token string) (identity.User, identity.Session, error) {
	if token != a.token {
		return identity.User{}, identity.Session{}, errors.New("invalid session")
	}
	sum := sha256.Sum256([]byte("csrf-value"))
	return identity.User{ID: "user-id", Email: "user@example.com"}, identity.Session{ID: "session-id", CSRFHash: hex.EncodeToString(sum[:])}, nil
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
