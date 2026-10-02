// Package user exposes HTTP handlers for identity and authentication use cases.
// Package user 为身份与认证用例提供 HTTP 处理器。
package user

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

// Register installs identity endpoints with explicit application and security dependencies.
// Register 使用显式应用服务与安全依赖注册身份端点。
func Register(engine *gin.Engine, service *identity.Service, cache *redis.Client, cfg config.IdentityConfig) {
	if engine == nil || service == nil {
		return
	}
	api := engine.Group("/api/v1")
	api.GET("/auth/csrf", csrfHandler(service, cfg))
	public := api.Group("")
	public.Use(middleware.NoStore(), middleware.SameOriginCSRF(cfg.WebBaseURL))
	public.POST("/auth/register", middleware.RateLimitIdentity(cache, "identity-registration", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !decode(c, &in) {
			return
		}
		if err := service.Register(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if the address can be registered, a verification message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/email-verification/resend", middleware.RateLimitIdentity(cache, "identity-registration", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !decode(c, &in) {
			return
		}
		if err := service.ResendVerification(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if verification is available, a message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/email-verification/confirm", middleware.RateLimit(cache, "identity-confirm", 20, time.Hour, nil), func(c *gin.Context) {
		var in v1.ConfirmRegistrationRequest
		if !decode(c, &in) {
			return
		}
		u, err := service.ConfirmRegistration(c.Request.Context(), in.Token, in.Password, in.DisplayName)
		if err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusCreated, "account verified", userResponse(u))
	})
	public.POST("/auth/login", middleware.RateLimitIdentity(cache, "identity-login", 30, 10, time.Minute, 15*time.Minute, 0), func(c *gin.Context) {
		var in v1.LoginRequest
		if !decode(c, &in) {
			return
		}
		if old, err := c.Cookie(middleware.SessionCookie); err == nil {
			if u, s, e := service.Authenticate(c.Request.Context(), old); e == nil {
				if e := service.Logout(c.Request.Context(), u.ID, s.ID); e != nil {
					fail(c, e)
					return
				}
			}
		}
		u, s, secret, err := service.Login(c.Request.Context(), in.Email, in.Password)
		if err != nil {
			fail(c, err)
			return
		}
		setSessionCookies(c, cfg, s, secret)
		parts := strings.SplitN(secret, ".", 2)
		common.Success(c, gin.H{"user": userResponse(u), "csrf_token": parts[1]})
	})
	public.POST("/auth/password/forgot", middleware.RateLimitIdentity(cache, "identity-reset", 30, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !decode(c, &in) {
			return
		}
		if err := service.RequestPasswordReset(c.Request.Context(), in.Email); err != nil {
			fail(c, err)
			return
		}
		common.Response(c, http.StatusAccepted, "if the account exists, a reset message will be sent", v1.MessageResponse{Status: "accepted"})
	})
	public.POST("/auth/password/reset", middleware.RateLimit(cache, "identity-reset-complete", 20, time.Hour, nil), func(c *gin.Context) {
		var in v1.PasswordResetRequest
		if !decode(c, &in) {
			return
		}
		if err := service.ResetPassword(c.Request.Context(), in.Token, in.NewPassword); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "password reset"})
	})
	public.POST("/auth/github/start", middleware.RateLimit(cache, "identity-github-start", 10, time.Minute, nil), func(c *gin.Context) {
		var in v1.GitHubStartRequest
		if !decode(c, &in) {
			return
		}
		userID, sessionID := "", ""
		var authTime int64
		if in.Intent != "login" {
			raw, err := c.Cookie(middleware.SessionCookie)
			if err != nil {
				fail(c, domain.ErrInvalidToken)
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
		authURL, browser, err := service.BeginGitHub(c.Request.Context(), in.Intent, userID, sessionID, authTime)
		if err != nil {
			fail(c, err)
			return
		}
		setCookie(c, cfg, "__Host-kc_oauth_flow", browser, 600, true)
		common.Success(c, v1.GitHubStartResponse{AuthorizationURL: authURL})
	})
	api.GET("/auth/github/callback", middleware.RateLimit(cache, "identity-github-callback", 10, time.Minute, nil), func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Header("Referrer-Policy", "no-referrer")
		browser, _ := c.Cookie("__Host-kc_oauth_flow")
		raw, _ := c.Cookie(middleware.SessionCookie)
		_, s, secret, err := service.CompleteGitHub(c.Request.Context(), c.Query("code"), c.Query("state"), browser, raw)
		setCookie(c, cfg, "__Host-kc_oauth_flow", "", -1, true)
		if err != nil {
			c.Redirect(http.StatusSeeOther, strings.TrimRight(cfg.WebBaseURL, "/")+"/login?error=github")
			return
		}
		setSessionCookies(c, cfg, s, secret)
		c.Redirect(http.StatusSeeOther, strings.TrimRight(cfg.WebBaseURL, "/")+"/auth/callback")
	})

	auth := api.Group("")
	auth.Use(middleware.NoStore(), middleware.IdentityAuth(service), middleware.SameOriginCSRF(cfg.WebBaseURL))
	auth.GET("/users/me", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		u, err := service.Me(c.Request.Context(), p.UserID)
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, userResponse(u))
	})
	auth.GET("/users/me/sessions", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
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
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.Logout(c.Request.Context(), p.UserID, c.Param("id")); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, v1.MessageResponse{Status: "session revoked"})
	})
	auth.POST("/auth/logout", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		clearCookies(c, cfg)
		if err := service.Logout(c.Request.Context(), p.UserID, p.SessionID); err != nil {
			fail(c, err)
			return
		}
		common.Success(c, v1.MessageResponse{Status: "signed out"})
	})
	auth.POST("/auth/logout-all", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.LogoutAll(c.Request.Context(), p.UserID); err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		common.Success(c, v1.MessageResponse{Status: "all sessions revoked"})
	})
	auth.POST("/users/me/password", middleware.RateLimit(cache, "identity-password-change", 10, 15*time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.ChangePasswordRequest
		if !decode(c, &in) {
			return
		}
		s, secret, err := service.ChangePassword(c.Request.Context(), p.UserID, in.CurrentPassword, in.NewPassword)
		if err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		setSessionCookies(c, cfg, s, secret)
		parts := strings.SplitN(secret, ".", 2)
		common.Success(c, gin.H{"csrf_token": parts[1]})
	})
	auth.POST("/auth/reauthenticate", middleware.RateLimit(cache, "identity-reauthenticate", 20, 15*time.Minute, nil), func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		var in v1.ReauthenticateRequest
		if !decode(c, &in) {
			return
		}
		s, secret, err := service.Reauthenticate(c.Request.Context(), p.UserID, p.SessionID, in.Password)
		if err != nil {
			fail(c, err)
			return
		}
		clearCookies(c, cfg)
		setSessionCookies(c, cfg, s, secret)
		parts := strings.SplitN(secret, ".", 2)
		common.Success(c, gin.H{"csrf_token": parts[1]})
	})
	auth.DELETE("/users/me/identities/github", func(c *gin.Context) {
		p, _ := middleware.CurrentPrincipal(c)
		if err := service.UnlinkGitHub(c.Request.Context(), p.UserID, p.AuthTime); err != nil {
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
		token, _ := c.Cookie(middleware.CSRFCookie)
		if raw, err := c.Cookie(middleware.SessionCookie); err == nil {
			if _, session, e := service.Authenticate(c.Request.Context(), raw); e == nil {
				if service.VerifyCSRF(session, token) {
					common.Success(c, v1.CSRFResponse{Token: token})
					return
				}
				token, e = service.RotateCSRF(c.Request.Context(), session)
				if e != nil {
					fail(c, domain.ErrUnavailable)
					return
				}
				setCSRFCookie(c, cfg, token, time.Hour)
				common.Success(c, v1.CSRFResponse{Token: token})
				return
			} else if !errors.Is(e, domain.ErrInvalidToken) && !errors.Is(e, domain.ErrNotFound) {
				fail(c, domain.ErrUnavailable)
				return
			}
		}
		if token == "" {
			var err error
			token, err = service.IssueAnonymousCSRF()
			if err != nil {
				fail(c, domain.ErrUnavailable)
				return
			}
		}
		if token == "" {
			fail(c, domain.ErrUnavailable)
			return
		}
		setCSRFCookie(c, cfg, token, time.Hour)
		common.Success(c, v1.CSRFResponse{Token: token})
	}
}

func decode(c *gin.Context, target any) bool {
	if !strings.HasPrefix(strings.ToLower(c.GetHeader("Content-Type")), "application/json") {
		common.Fail(c, common.NewBadRequest("JSON content type is required", nil))
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	decoder := json.NewDecoder(c.Request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		common.Fail(c, common.NewBadRequest("invalid request body", err))
		return false
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		common.Fail(c, common.NewBadRequest("request must contain one JSON value", nil))
		return false
	}
	return true
}
func setSessionCookies(c *gin.Context, cfg config.IdentityConfig, s identity.Session, secret string) {
	parts := strings.SplitN(secret, ".", 2)
	if len(parts) != 2 {
		return
	}
	maxAge := int(time.Until(time.Unix(s.ExpiresAt, 0)).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	setCookie(c, cfg, middleware.SessionCookie, parts[0], maxAge, true)
	setCSRFCookie(c, cfg, parts[1], time.Duration(maxAge)*time.Second)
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
	return v1.UserResponse{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName}
}
func fail(c *gin.Context, err error) {
	var appErr *common.AppError
	if errors.As(err, &appErr) {
		common.Fail(c, err)
		return
	}
	switch {
	case errors.Is(err, domain.ErrInvalidCredentials), errors.Is(err, domain.ErrInvalidToken):
		common.Fail(c, common.NewUnauthorized("credentials are invalid or expired", err))
	case errors.Is(err, domain.ErrInvalidEmail), errors.Is(err, domain.ErrInvalidPassword), errors.Is(err, domain.ErrCommonPassword), errors.Is(err, domain.ErrInvalidDisplayName):
		common.Fail(c, common.NewBadRequest(err.Error(), err))
	case errors.Is(err, domain.ErrReauthenticationRequired):
		common.Fail(c, common.NewForbidden("recent authentication is required", err))
	case errors.Is(err, domain.ErrConflict), errors.Is(err, domain.ErrAccountLinkRequired):
		common.Fail(c, common.NewConflict("account conflicts with existing data", err))
	case errors.Is(err, domain.ErrUnavailable), errors.Is(err, domain.ErrGitHubUnavailable):
		common.Fail(c, common.NewUnavailable("identity service is temporarily unavailable", err))
	case errors.Is(err, domain.ErrGitHubEmailMissing):
		common.Fail(c, common.NewConflict("GitHub account needs a verified primary email", err))
	case errors.Is(err, domain.ErrNotFound):
		common.Fail(c, common.NewNotFound("identity resource not found", err))
	default:
		common.Fail(c, common.NewInternal("identity operation failed", err))
	}
}
