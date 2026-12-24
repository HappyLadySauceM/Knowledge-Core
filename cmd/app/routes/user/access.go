package user

import (
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	mw "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"

	id "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	n "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
)

func source(c *gin.Context) id.Source {
	ua := c.Request.UserAgent()
	device := "浏览器"
	for _, k := range []string{"Edg", "Firefox", "Chrome", "Safari"} {
		if strings.Contains(ua, k+"/") {
			device = k
			break
		}
	}
	for _, k := range []string{"Android", "iPhone", "iPad", "Windows", "Macintosh", "Linux"} {
		if strings.Contains(ua, k) {
			device += " · " + k
			break
		}
	}
	return id.Source{IP: mw.SourceIP(c), Device: device, DeviceKey: optionalCookie(c, "__Host-kc_device")}
}
func trackSession(c *gin.Context, s *id.Service, r id.AuthenticationResult, kind, detail string) {
	src := source(c)
	if src.DeviceKey == "" {
		src.DeviceKey = rand.Text()
		c.SetSameSite(http.SameSiteLaxMode)
		c.SetCookie("__Host-kc_device", src.DeviceKey, 86400*180, "/", "", true, true)
	}
	s.Track(c.Request.Context(), src, id.SecurityEvent{Kind: kind, UserID: r.User.ID, SessionID: r.Session.ID, Detail: detail})
}
func principal(c *gin.Context) id.Session {
	p, _ := mw.CurrentPrincipal(c)
	return id.Session{ID: p.SessionID, UserID: p.UserID, AuthTime: p.AuthTime}
}
func reply(c *gin.Context, v any, e error) {
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, v)
}
func accessRoutes(public, auth *gin.RouterGroup, s *id.Service, owners *org.Service, l *mw.IdentityLimiter, cfg config.IdentityConfig) {
	if !s.AccessEnabled() {
		return
	}
	public.GET("/auth/options", func(c *gin.Context) {
		ctx := c.Request.Context()
		v, e := s.AuthSettings(ctx)
		if e != nil {
			fail(c, e)
			return
		}
		m, e := s.Mail().Settings(ctx)
		if e != nil {
			fail(c, e)
			return
		}
		enabled := []string{}
		for _, key := range []string{"github", "google", "qq", "wechat"} {
			if v.Channels[key].Enabled {
				enabled = append(enabled, key)
			}
		}
		common.Success(c, gin.H{"providers": enabled, "mail": m.Enabled, "recovery": m.Enabled && m.Recovery, "verify": m.Enabled && m.Verify})
	})
	auth.GET("/users/me/identities", func(c *gin.Context) {
		b, p, v, e := s.Identities(c.Request.Context(), principal(c).UserID)
		reply(c, gin.H{"bound": b, "password": p, "verified": v}, e)
	})
	auth.POST("/users/me/email/verify", l.Limit("identity-verify", 10, 5, time.Hour, time.Hour, time.Minute), func(c *gin.Context) {
		var in v1.EmailRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		current := principal(c)
		_, password, _, e := s.Identities(c.Request.Context(), current.UserID)
		if e != nil {
			fail(c, e)
			return
		}
		if !s.Recent(c.Request.Context(), current, password) {
			fail(c, id.ErrReauthenticationRequired)
			return
		}
		reply(c, nil, s.VerifyAddress(c.Request.Context(), current.UserID, in.Email, "", ""))
	})
	public.POST("/auth/email/confirm", l.RateLimit("identity-reset-complete", 20, time.Hour, nil), func(c *gin.Context) {
		var in v1.EmailConfirmation
		if !common.DecodeJSON(c, &in) {
			return
		}
		u, _, _ := s.InspectSession(c.Request.Context(), optionalCookie(c, mw.SessionCookie))
		reply(c, nil, s.ConfirmAddress(c.Request.Context(), in.Token, u.ID, in.Password))
	})
	finish := func(c *gin.Context, r id.AuthenticationResult, e error, kind string) {
		if e != nil {
			fail(c, e)
			return
		}
		trackSession(c, s, r, kind, "")
		setSessionCookies(c, cfg, r)
		common.Success(c, gin.H{"csrf_token": r.CSRFToken})
	}
	auth.POST("/users/me/password/set", l.RateLimit("identity-password-change", 20, 15*time.Minute, nil), l.RateLimit("user-password", 10, 15*time.Minute, func(c *gin.Context) string { return principal(c).UserID }), func(c *gin.Context) {
		var in v1.ReauthenticateRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		r, e := s.SetPassword(c.Request.Context(), principal(c), in.Password)
		finish(c, r, e, "password")
	})
	accountKey := func(c *gin.Context) string { return principal(c).UserID }
	bind := auth.Group("/users/me/identities", l.RateLimit("oauth-bind", 10, 15*time.Minute, nil), l.RateLimit("oauth-user", 5, 15*time.Minute, accountKey))
	bind.DELETE("/:provider", func(c *gin.Context) {
		r, e := s.Unbind(c.Request.Context(), principal(c), c.Param("provider"))
		finish(c, r, e, "unbind")
	})
	begin := func(intent string) gin.HandlerFunc {
		return func(c *gin.Context) {
			url, browser, e := s.BeginOAuth(c.Request.Context(), c.Param("provider"), intent, principal(c))
			if e != nil {
				fail(c, e)
				return
			}
			setCookie(c, cfg, mw.OAuthFlowCookie, browser, int(id.OAuthFlowTTL.Seconds()), true)
			common.Success(c, gin.H{"url": url})
		}
	}
	public.POST("/auth/oauth/:provider/start", l.RateLimit("oauth-start", 30, time.Minute, nil), begin(id.OAuthLogin))
	bind.POST("/:provider/bind", begin(id.OAuthLink))
	bind.POST("/:provider/reauthenticate", begin(id.OAuthReauthenticate))
	public.GET("/auth/oauth/:provider/callback", l.RateLimit("oauth-callback", 60, time.Minute, nil), func(c *gin.Context) {
		key := c.Param("provider")
		ctx := c.Request.Context()
		r, intent, e := s.CompleteOAuth(ctx, key, id.CompleteGitHubCommand{Code: c.Query("code"), State: c.Query("state"), Browser: optionalCookie(c, mw.OAuthFlowCookie), Cookie: optionalCookie(c, mw.SessionCookie)})
		setCookie(c, cfg, mw.OAuthFlowCookie, "", -1, true)
		if e != nil {
			result := "failed"
			if errors.Is(e, id.ErrAccountLinkRequired) {
				result = "link"
			} else if errors.Is(e, id.ErrConflict) {
				result = "closed"
			} else if errors.Is(e, id.ErrInvalidToken) && c.Query("error") == "" {
				s.Track(ctx, source(c), id.SecurityEvent{Kind: "invalid_callback", Level: "low"})
			}
			c.Redirect(303, "/login?oauth="+result)
			return
		}
		kind := "login"
		if intent == id.OAuthLink {
			kind = "bind"
		} else if intent == id.OAuthReauthenticate {
			kind = "external_reauth"
		}
		trackSession(c, s, r, kind, key)
		setSessionCookies(c, cfg, r)
		target := "/account"
		if r.User.MustChangePassword {
			target = "/force-password-change"
		} else if sites, e := owners.List(ctx, r.User.ID); e == nil && len(sites) == 1 && sites[0].Role == "owner" {
			target = "/admin/account"
		}
		c.Redirect(303, target)
	})
	auth.GET("/users/me/security-events", func(c *gin.Context) {
		rows, e := s.Events(c.Request.Context(), id.EventFilter{User: principal(c).UserID}, true)
		reply(c, rows, e)
	})
	admin := auth.Group("/admin", mw.SiteOwner(owners), func(c *gin.Context) {
		if c.Request.Method != "GET" && !s.Recent(c.Request.Context(), principal(c), true) {
			fail(c, id.ErrReauthenticationRequired)
			c.Abort()
			return
		}
		c.Next()
	})
	admin.GET("/settings/mail", func(c *gin.Context) { v, e := s.Mail().Settings(c.Request.Context()); reply(c, v, e) })
	admin.PUT("/settings/mail", func(c *gin.Context) {
		var v n.MailSettings
		if !common.DecodeJSON(c, &v) {
			return
		}
		if e := s.Mail().Save(c.Request.Context(), v); e != nil {
			fail(c, id.ErrConflict)
			return
		}
		auditConfig(c, s, "mail")
	})
	admin.POST("/settings/mail/test", l.RateLimit("mail-test", 5, time.Hour, nil), func(c *gin.Context) {
		var in mailTest
		if !common.DecodeJSON(c, &in) {
			return
		}
		if e := s.Mail().Test(c.Request.Context(), in.Settings, in.To); e != nil {
			common.Fail(c, common.NewBadRequest("SMTP test failed", nil))
			return
		}
		common.Success(c, nil)
	})
	admin.GET("/settings/auth", func(c *gin.Context) { v, e := s.AuthSettings(c.Request.Context()); reply(c, v, e) })
	admin.PUT("/settings/auth", func(c *gin.Context) {
		var v id.AuthSettings
		if !common.DecodeJSON(c, &v) {
			return
		}
		num, e := s.SaveAuth(c.Request.Context(), v)
		if e != nil {
			fail(c, e)
			return
		}
		if num > 0 {
			common.Success(c, gin.H{"affected": num})
			return
		}
		auditConfig(c, s, "oauth")
	})
	admin.GET("/security/policy", func(c *gin.Context) { p, e := s.Policy(c.Request.Context()); reply(c, p, e) })
	admin.PUT("/security/policy", func(c *gin.Context) {
		var p id.Policy
		if !common.DecodeJSON(c, &p) {
			return
		}
		if e := s.SavePolicy(c.Request.Context(), p); e != nil {
			fail(c, e)
			return
		}
		auditConfig(c, s, "policy")
	})
	admin.GET("/security/overview", func(c *gin.Context) {
		v, e := s.Overview(c.Request.Context())
		memory, proxy := s.Deployment()
		reply(c, gin.H{"counts": v, "memory": memory, "proxy": proxy, "ip": mw.SourceIP(c)}, e)
	})
	for _, path := range []string{"events", "restrictions"} {
		admin.GET("/security/"+path, func(c *gin.Context) {
			offset, e := strconv.Atoi(c.DefaultQuery("offset", "0"))
			if e != nil {
				fail(c, id.ErrConflict)
				return
			}
			rows, e := s.Events(c.Request.Context(), id.EventFilter{Active: path == "restrictions", Query: c.Query("q"), Kind: c.Query("kind"), Offset: offset}, false)
			reply(c, rows, e)
		})
	}
	admin.POST("/security/restrictions", func(c *gin.Context) {
		var in restrictionRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		reply(c, nil, s.Ban(c.Request.Context(), principal(c).UserID, source(c), in.IP, in.Reason, in.Minutes))
	})
	admin.DELETE("/security/restrictions/:id", func(c *gin.Context) {
		reply(c, nil, s.Unlock(c.Request.Context(), principal(c).UserID, source(c), c.Param("id"), ""))
	})
	admin.POST("/security/users/:id/unlock", func(c *gin.Context) {
		reply(c, nil, s.Unlock(c.Request.Context(), principal(c).UserID, source(c), "", c.Param("id")))
	})
}
func auditConfig(c *gin.Context, s *id.Service, kind string) {
	s.Track(c.Request.Context(), source(c), id.SecurityEvent{Actor: principal(c).UserID, Kind: "configuration", Detail: kind})
	common.Success(c, gin.H{"affected": 0})
}

type mailTest struct {
	Settings n.MailSettings `json:"Settings"`
	To       string         `json:"To"`
}

type restrictionRequest struct {
	IP      string `json:"IP"`
	Reason  string `json:"Reason"`
	Minutes int    `json:"Minutes"`
}
