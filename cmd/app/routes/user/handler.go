// Package user exposes HTTP handlers for identity and authentication use cases.
// Package user 为身份与认证用例提供 HTTP 处理器。
package user

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
)

// Register installs identity endpoints with explicit application and security dependencies.
// Register 使用显式应用服务与安全依赖注册身份端点。
func Register(engine *gin.Engine, service *identity.Service, limiter *middleware.IdentityLimiter, cfg config.IdentityConfig) {
	if engine == nil || service == nil {
		return
	}
	api := engine.Group("/api/v1")
	api.GET("/auth/csrf", csrfHandler(service, cfg))
	public := api.Group("")
	public.Use(middleware.NoStore(), middleware.SameOriginCSRF(cfg.WebBaseURL))
	public.POST("/auth/register", limiter.Limit("identity-registration", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		if err := service.Register(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if the address can be registered, a verification message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/email-verification/resend", limiter.Limit("identity-registration", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		if err := service.ResendVerification(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if verification is available, a message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/email-verification/confirm", limiter.RateLimit("identity-confirm", 20, time.Hour, nil), func(c *gin.Context) {
		var in v1.ConfirmRegistrationRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		u, err := service.ConfirmRegistration(c.Request.Context(), identity.ConfirmRegistrationCommand{Token: in.Token, Password: in.Password, DisplayName: in.DisplayName})
		if err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusCreated, "account verified", userResponse(u))
	})
	public.POST("/auth/login", limiter.Limit("identity-login", 30, 10, time.Minute, 15*time.Minute, 0), func(c *gin.Context) {
		var in v1.LoginRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		old := optionalCookie(c, middleware.SessionCookie)
		result, err := service.Login(c.Request.Context(), identity.LoginCommand{Identifier: in.Identifier, Password: in.Password, PreviousCookie: old})
		if err != nil {
			fail(c, err)
			return
		}
		setSessionCookies(c, cfg, result)

		common.Success(c, gin.H{"user": userResponse(result.User), "csrf_token": result.CSRFToken})
	})
	public.POST("/auth/password/forgot", limiter.Limit("identity-reset", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		if err := service.RequestPasswordReset(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if the account exists, a reset message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/password/reset", limiter.RateLimit("identity-reset-complete", 20, time.Hour, nil), func(c *gin.Context) {
		var in v1.PasswordResetRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		if err := service.ResetPassword(c.Request.Context(), identity.ResetPasswordCommand{Token: in.Token, Password: in.NewPassword}); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "password reset"})
	})
	public.POST("/auth/github/start", limiter.RateLimit("identity-github-start", 10, time.Minute, nil), func(c *gin.Context) {
		var in v1.GitHubStartRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		userID, sessionID := "", ""
		var authTime int64
		if in.Intent != identity.OAuthLogin {
			raw, err := c.Cookie(middleware.SessionCookie)
			if err != nil {
				fail(c, identity.ErrInvalidToken)
				return
			}
			u, s, err := service.Authenticate(c.Request.Context(), raw)
			if err != nil {
				fail(c, err)
				return
			}
			if !service.VerifyCSRF(s, c.GetHeader("X-CSRF-Token")) {
				common.Fail(c, common.NewForbidden("invalid request token", nil))
				return
			}
			userID, sessionID, authTime = u.ID, s.ID, s.AuthTime
		}
		authURL, browser, err := service.BeginGitHub(c.Request.Context(), identity.BeginGitHubCommand{Intent: in.Intent, UserID: userID, SessionID: sessionID, AuthTime: authTime})
		if err != nil {
			fail(c, err)
			return
		}
		setCookie(c, cfg, middleware.OAuthFlowCookie, browser, int(identity.OAuthFlowTTL.Seconds()), true)
		common.Success(c, v1.GitHubStartResponse{AuthorizationURL: authURL})
	})
	api.GET("/auth/github/callback", limiter.RateLimit("identity-github-callback", 10, time.Minute, nil), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		browser := optionalCookie(c, middleware.OAuthFlowCookie)
		raw := optionalCookie(c, middleware.SessionCookie)
		result, err := service.CompleteGitHub(c.Request.Context(), identity.CompleteGitHubCommand{Code: c.Query("code"), State: c.Query("state"), Browser: browser, Cookie: raw})
		setCookie(c, cfg, middleware.OAuthFlowCookie, "", -1, true)
		if err != nil {
			c.Redirect(http.StatusSeeOther, strings.TrimRight(cfg.WebBaseURL, "/")+"/login?error=github")
			return
		}
		setSessionCookies(c, cfg, result)
		c.Redirect(http.StatusSeeOther, strings.TrimRight(cfg.WebBaseURL, "/")+"/auth/callback")
	})

	auth := api.Group("")
	auth.Use(middleware.NoStore(), middleware.IdentityAuth(service), middleware.SameOriginCSRF(cfg.WebBaseURL))
	auth.GET(middleware.IdentityRoute(middleware.IdentityPathMe), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		u, err := service.Me(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, userResponse(u))
	})
	auth.GET("/users/me/sessions", func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		sessions, err := service.Sessions(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		out := make([]v1.SessionResponse, 0, len(sessions))
		for _, v := range sessions {
			out = append(out, v1.SessionResponse{ID: v.ID, AuthTime: v.AuthTime, LastSeenAt: v.LastSeenAt, ExpiresAt: v.ExpiresAt})
		}
		common.Success(c, out)
	})
	auth.DELETE("/users/me/sessions/:id", func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		if err := service.Logout(c.Request.Context(), identity.RevokeSessionCommand{UserID: p.UserID, SessionID: c.Param("id")}); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, v1.MessageResponse{Status: "session revoked"})
	})
	auth.POST(middleware.IdentityRoute(middleware.IdentityPathLogout), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		if err := service.Logout(c.Request.Context(), identity.RevokeSessionCommand{UserID: p.UserID, SessionID: p.SessionID}); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "signed out"})
	})
	auth.POST(middleware.IdentityRoute(middleware.IdentityPathLogoutAll), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		if err := service.LogoutAll(c.Request.Context(), p.UserID); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "all sessions revoked"})
	})
	auth.POST(middleware.IdentityRoute(middleware.IdentityPathMeUsername), limiter.RateLimit("identity-username-change", 10, 15*time.Minute, nil), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		var in v1.SetUsernameRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		u, err := service.SetUsername(c.Request.Context(), identity.SetUsernameCommand{UserID: p.UserID, Username: in.Username, ExpectedVersion: in.ExpectedVersion})
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, userResponse(u))
	})
	auth.POST(middleware.IdentityRoute(middleware.IdentityPathMePassword), limiter.RateLimit("identity-password-change", 10, 15*time.Minute, nil), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		var in v1.ChangePasswordRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		result, err := service.ChangePassword(c.Request.Context(), identity.ChangePasswordCommand{UserID: p.UserID, CurrentPassword: in.CurrentPassword, NewPassword: in.NewPassword})
		if err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		setSessionCookies(c, cfg, result)

		common.Success(c, gin.H{"csrf_token": result.CSRFToken})
	})
	auth.POST("/auth/reauthenticate", limiter.RateLimit("identity-reauthenticate", 20, 15*time.Minute, nil), func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		var in v1.ReauthenticateRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		result, err := service.Reauthenticate(c.Request.Context(), identity.ReauthenticateCommand{UserID: p.UserID, SessionID: p.SessionID, Password: in.Password})
		if err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		setSessionCookies(c, cfg, result)

		common.Success(c, gin.H{"csrf_token": result.CSRFToken})
	})
	auth.DELETE("/users/me/identities/github", func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		if err := service.UnlinkGitHub(c.Request.Context(), identity.UnlinkGitHubCommand{UserID: p.UserID, AuthTime: p.AuthTime}); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "identity unlinked; sign in again"})
	})
}

type csrfIssuer interface {
	IssueAnonymousCSRF() (string, error)
	Authenticate(context.Context, string) (identity.User, identity.Session, error)
	VerifyCSRF(identity.Session, string) bool
	RotateCSRF(context.Context, identity.Session) (string, error)
}

func csrfHandler(service csrfIssuer, cfg config.IdentityConfig) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		token := optionalCookie(c, middleware.CSRFCookie)
		if raw, err := c.Cookie(middleware.SessionCookie); err == nil {
			if _, session, operationErr := service.Authenticate(c.Request.Context(), raw); operationErr == nil {
				if service.VerifyCSRF(session, token) {
					common.Success(c, v1.CSRFResponse{Token: token})
					return
				}
				token, operationErr = service.RotateCSRF(c.Request.Context(), session)
				if operationErr != nil {
					fail(c, operationErr)
					return
				}
				setCSRFCookie(c, cfg, token, time.Hour)
				common.Success(c, v1.CSRFResponse{Token: token})
				return
			} else if !errors.Is(operationErr, identity.ErrInvalidToken) && !errors.Is(operationErr, identity.ErrNotFound) {
				fail(c, operationErr)
				return
			}
		}
		if token == "" {
			var err error
			token, err = service.IssueAnonymousCSRF()
			if err != nil {
				fail(c, identity.ErrUnavailable)
				return
			}
		}
		if token == "" {
			fail(c, identity.ErrUnavailable)
			return
		}
		setCSRFCookie(c, cfg, token, time.Hour)
		common.Success(c, v1.CSRFResponse{Token: token})
	}
}

func setSessionCookies(c *gin.Context, cfg config.IdentityConfig, result identity.AuthenticationResult) {
	maxAge := int(time.Until(time.Unix(result.Session.ExpiresAt, 0)).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	setCookie(c, cfg, middleware.SessionCookie, result.SessionToken, maxAge, true)
	setCSRFCookie(c, cfg, result.CSRFToken, time.Duration(maxAge)*time.Second)
}
func setCSRFCookie(c *gin.Context, cfg config.IdentityConfig, token string, ttl time.Duration) {
	age := int(ttl.Seconds())
	if age < 1 {
		age = 1
	}
	setCookie(c, cfg, middleware.CSRFCookie, token, age, false)
}
func clearCookies(c *gin.Context, cfg config.IdentityConfig) {
	setCookie(c, cfg, middleware.SessionCookie, "", -1, true)
	setCookie(c, cfg, middleware.CSRFCookie, "", -1, false)
}
func setCookie(c *gin.Context, cfg config.IdentityConfig, name, value string, maxAge int, httpOnly bool) {
	cookie := http.Cookie{Name: name, Value: value, Path: "/", MaxAge: maxAge, Secure: cfg.CookieSecure, HttpOnly: httpOnly, SameSite: http.SameSiteLaxMode}
	c.Writer.Header().Add("Set-Cookie", cookie.String())
}
func userResponse(u identity.User) v1.UserResponse {
	return v1.UserResponse{ID: u.ID, Username: u.Username, Email: u.Email, DisplayName: u.DisplayName, MustChangePassword: u.MustChangePassword}
}
func fail(c *gin.Context, err error) {
	if common.FailCommon(c, err) {
		return
	}
	switch {
	case errors.Is(err, identity.ErrInvalidCredentials), errors.Is(err, identity.ErrInvalidToken):
		common.Fail(c, common.NewUnauthorized("credentials are invalid or expired", err))
	case errors.Is(err, identity.ErrInvalidEmail), errors.Is(err, identity.ErrInvalidPassword), errors.Is(err, identity.ErrCommonPassword), errors.Is(err, identity.ErrInvalidDisplayName), errors.Is(err, identity.ErrInvalidUsername):
		common.Fail(c, common.NewBadRequest(err.Error(), err))
	case errors.Is(err, identity.ErrReauthenticationRequired):
		common.Fail(c, common.NewForbidden("recent authentication is required", err))
	case errors.Is(err, identity.ErrConflict), errors.Is(err, identity.ErrAccountLinkRequired):
		common.Fail(c, common.NewConflict("account conflicts with existing data", err))
	case errors.Is(err, identity.ErrUnavailable), errors.Is(err, identity.ErrGitHubUnavailable):
		common.Fail(c, common.NewUnavailable("identity service is temporarily unavailable", err))
	case errors.Is(err, identity.ErrGitHubEmailMissing):
		common.Fail(c, common.NewConflict("GitHub account needs a verified primary email", err))
	case errors.Is(err, identity.ErrNotFound):
		common.Fail(c, common.NewNotFound("identity resource not found", err))
	default:
		common.Fail(c, common.NewInternal("identity operation failed", err))
	}
}

// optionalCookie treats an absent browser cookie as an empty optional input.
// optionalCookie 将浏览器 Cookie 缺失作为空的可选输入。
func optionalCookie(c *gin.Context, name string) string {
	value, err := c.Cookie(name)
	if err != nil {
		return ""
	}
	return value
}
