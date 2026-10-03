package user

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
)

// TestAuthenticationCookiesKeepSecretsSeparate checks the structured authentication wire boundary.
// TestAuthenticationCookiesKeepSecretsSeparate 检查结构化认证结果的传输边界。
func TestAuthenticationCookiesKeepSecretsSeparate(t *testing.T) {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	result := identity.AuthenticationResult{Session: identity.Session{ExpiresAt: time.Now().Add(time.Hour).Unix()}, SessionToken: strings.Repeat("a", 43), CSRFToken: strings.Repeat("b", 43)}
	setSessionCookies(c, config.IdentityConfig{CookieSecure: true}, result)
	cookies := recorder.Result().Cookies()
	if len(cookies) != 2 {
		t.Fatalf("cookies=%d", len(cookies))
	}
	values := map[string]*http.Cookie{}
	for _, cookie := range cookies {
		values[cookie.Name] = cookie
		if !cookie.Secure || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteLaxMode || cookie.MaxAge <= 0 {
			t.Fatal("cookie security attributes lost", cookie.Name)
		}
	}
	session, csrf := values[middleware.SessionCookie], values[middleware.CSRFCookie]
	if session == nil || csrf == nil || session.Value != result.SessionToken || csrf.Value != result.CSRFToken || !session.HttpOnly || csrf.HttpOnly {
		t.Fatal("authentication secrets or visibility confused")
	}
}

func TestPublicErrorsPreserveFailureCategoriesWithoutDetails(t *testing.T) {
	for _, test := range []struct {
		err    error
		status int
	}{
		{fmt.Errorf("private SQL secret: %w", identity.ErrUnavailable), http.StatusServiceUnavailable},
		{context.Canceled, http.StatusRequestTimeout},
		{context.DeadlineExceeded, http.StatusGatewayTimeout},
		{errors.New("private SQL secret"), http.StatusInternalServerError},
	} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		fail(c, test.err)
		if recorder.Code != test.status || strings.Contains(recorder.Body.String(), "private SQL secret") {
			t.Fatalf("unsafe failure mapping: %d %s", recorder.Code, recorder.Body.String())
		}
	}
}
