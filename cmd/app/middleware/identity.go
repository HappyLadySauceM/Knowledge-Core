package middleware

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"github.com/gin-gonic/gin"
)

const (
	SessionCookie   = "__Host-kc_session"
	CSRFCookie      = "__Host-kc_csrf"
	PrincipalKey    = "identity_principal"
	OAuthFlowCookie = "__Host-kc_oauth_flow"
)

// Authenticated identity endpoint paths shared by route registration and the forced-password
// gate, so the whitelist cannot silently drift from the routes it permits.
// 由路由注册与强制改密门禁共享的认证身份端点路径，使白名单不会与其放行的路由静默漂移。
const (
	IdentityAPIPrefix      = "/api/v1"
	IdentityPathMe         = IdentityAPIPrefix + "/users/me"
	IdentityPathMePassword = IdentityAPIPrefix + "/users/me/password"
	IdentityPathMeUsername = IdentityAPIPrefix + "/users/me/username"
	IdentityPathLogout     = IdentityAPIPrefix + "/auth/logout"
	IdentityPathLogoutAll  = IdentityAPIPrefix + "/auth/logout-all"
)

// IdentityRoute converts a full identity endpoint path into its group-relative gin route.
// IdentityRoute 将完整身份端点路径转换为 gin 组内的相对路由。
func IdentityRoute(path string) string {
	return strings.TrimPrefix(path, IdentityAPIPrefix)
}

type Principal struct {
	AuthenticatedUser                     identity.User
	UserID, Email, DisplayName, SessionID string
	AuthTime                              int64
	CSRFHash                              string
}
type Authenticator interface {
	Authenticate(context.Context, string) (identity.User, identity.Session, error)
	VerifyCSRF(identity.Session, string) bool
}

// IdentityLimiter binds the temporary-state port, keeping route registration independent of backend types.
// IdentityLimiter 绑定临时状态端口，使路由注册不依赖后端类型。
type IdentityLimiter struct {
	cache   ephemeral.Store
	service *identity.Service
}

func NewIdentityLimiter(cache ephemeral.Store, svc ...*identity.Service) *IdentityLimiter {
	l := &IdentityLimiter{cache: cache}
	if len(svc) > 0 {
		l.service = svc[0]
	}
	return l
}
func (l *IdentityLimiter) Limit(scope string, ipLimit, accountLimit int64, ipWindow, accountWindow, minInterval time.Duration) gin.HandlerFunc {
	return l.dynamic(scope, ipLimit, func(n int64) gin.HandlerFunc {
		return RateLimitIdentity(l.cache, scope, n, accountLimit, ipWindow, accountWindow, minInterval)
	})
}
func (l *IdentityLimiter) RateLimit(scope string, limit int64, window time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	return l.dynamic(scope, limit, func(n int64) gin.HandlerFunc { return RateLimit(l.cache, scope, n, window, key) })
}

func SourceIP(c *gin.Context) string {
	a, e := netip.ParseAddr(c.ClientIP())
	if e != nil {
		return c.ClientIP()
	}
	return a.Unmap().String()
}
func (l *IdentityLimiter) dynamic(scope string, n int64, handler func(int64) gin.HandlerFunc) gin.HandlerFunc {
	return func(c *gin.Context) {
		limit := n
		if l.service != nil {
			var e error
			limit, e = l.service.RequestLimit(c.Request.Context(), SourceIP(c), scope, n)
			if e != nil {
				var t *identity.Throttled
				if errors.As(e, &t) {
					c.Header("Retry-After", strconv.FormatInt(t.Seconds, 10))
					common.Fail(c, common.NewTooManyRequests("too many requests", nil))
				} else {
					common.Fail(c, common.NewUnavailable("request limiter is unavailable", nil))
				}
				c.Abort()
				return
			}
		}
		handler(limit)(c)
		if c.IsAborted() && c.Writer.Status() == 429 && l.service != nil {
			l.service.Track(c.Request.Context(), identity.Source{IP: SourceIP(c)}, identity.SecurityEvent{Kind: "limited", Level: "medium", Detail: scope})
		}
	}
}

// NoStore prevents caching and referrer leakage on identity and organization responses.
// NoStore 阻止身份与组织响应被缓存或通过来源头泄露地址。
func NoStore() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store, private")
		c.Header("Referrer-Policy", "no-referrer")
		c.Next()
	}
}

// IdentityAuth authenticates the opaque host-only session cookie and rejects stale sessions.
// Accounts flagged with MustChangePassword may only read their profile, change the password, or sign out.
// IdentityAuth 校验不透明的 host-only 会话 Cookie，并拒绝已失效的会话。
// 标记强制改密的账号只能读取个人资料、修改密码或退出登录。
func IdentityAuth(service Authenticator) gin.HandlerFunc {
	return func(c *gin.Context) {
		cookie, err := c.Cookie(SessionCookie)
		if err != nil || service == nil {
			common.Fail(c, common.NewUnauthorized("authentication required", nil))
			c.Abort()
			return
		}
		user, session, err := service.Authenticate(c.Request.Context(), cookie)
		if err != nil {
			if common.FailCommon(c, err) {
				c.Abort()
				return
			}
			if errors.Is(err, identity.ErrInvalidToken) || errors.Is(err, identity.ErrNotFound) {
				common.Fail(c, common.NewUnauthorized("authentication required", err))
			} else {
				common.Fail(c, common.NewUnavailable("identity service is temporarily unavailable", err))
			}
			c.Abort()
			return
		}
		if user.MustChangePassword && !passwordChangeAllowed(c.Request.Method, c.Request.URL.Path) {
			common.Fail(c, common.NewForbidden("password change required before further access", nil))
			c.Abort()
			return
		}
		c.Set(PrincipalKey, Principal{AuthenticatedUser: user, UserID: user.ID, Email: user.Email, DisplayName: user.DisplayName, SessionID: session.ID, AuthTime: session.AuthTime, CSRFHash: session.CSRFHash})
		c.Next()
	}
}

// passwordChangeAllowed lists the authenticated endpoints usable before the forced password change.
// passwordChangeAllowed 列出强制改密前仍可使用的认证端点。
func passwordChangeAllowed(method, path string) bool {
	switch path {
	case IdentityPathMe:
		return method == http.MethodGet
	case IdentityPathMePassword, IdentityPathLogout, IdentityPathLogoutAll:
		return method == http.MethodPost
	default:
		return false
	}
}

// SameOriginCSRF requires an exact configured origin and a same-site double-submit token.
// SameOriginCSRF 要求来源与配置的站点 origin 完全相同，并校验双提交令牌。
// A webBaseURL of "*" allows any Origin for local development while keeping the double-submit token check.
// webBaseURL 为 "*" 时供本地开发放行任意来源，双提交令牌校验保持不变。
func SameOriginCSRF(webBaseURL string) gin.HandlerFunc {
	allowAll := strings.TrimSpace(webBaseURL) == "*"
	allowed := origin(webBaseURL)
	return func(c *gin.Context) {
		if !unsafeMethod(c.Request.Method) {
			c.Next()
			return
		}
		if !allowAll && (allowed == "" || origin(c.GetHeader("Origin")) != allowed) {
			common.Fail(c, common.NewForbidden("request origin is not allowed", nil))
			c.Abort()
			return
		}
		cookie, err := c.Cookie(CSRFCookie)
		header := c.GetHeader("X-CSRF-Token")
		if err != nil || header == "" || len(cookie) != len(header) || subtle.ConstantTimeCompare([]byte(cookie), []byte(header)) != 1 {
			common.Fail(c, common.NewForbidden("invalid request token", nil))
			c.Abort()
			return
		}
		if value, ok := c.Get(PrincipalKey); ok {
			principal, valid := value.(Principal)
			if !valid {
				common.Fail(c, common.NewForbidden("invalid request identity", nil))
				c.Abort()
				return
			}
			if !equalHash(principal.CSRFHash, header) {
				common.Fail(c, common.NewForbidden("invalid request token", nil))
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func CurrentPrincipal(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(PrincipalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}
func origin(value string) string {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return ""
	}
	return strings.ToLower(parsed.Scheme) + "://" + strings.ToLower(parsed.Host)
}
func unsafeMethod(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}
func equalHash(expected, value string) bool {
	if len(expected) != 64 {
		return false
	}
	sum := sha256.Sum256([]byte(value))
	return subtle.ConstantTimeCompare([]byte(expected), []byte(hex.EncodeToString(sum[:]))) == 1
}

// RateLimit rejects requests when a per-key fixed window is exhausted.
// RateLimit 在指定键的固定窗口额度耗尽时拒绝请求。
func RateLimit(cache ephemeral.Store, prefix string, limit int64, window time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cache == nil || limit < 1 || window <= 0 {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", nil))
			c.Abort()
			return
		}
		value := SourceIP(c)
		if key != nil {
			value = key(c)
		}
		value = strings.TrimSpace(value)
		if value == "" {
			value = SourceIP(c)
		}
		redisKey := rateKey(prefix, "request", value)
		delay, err := cache.AllowDelay(c.Request.Context(), []ephemeral.Counter{{Key: redisKey, Limit: limit, Window: window}})
		if err != nil {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", err))
			c.Abort()
			return
		}
		if delay > 0 {
			c.Header("Retry-After", strconv.FormatInt(int64((delay+time.Second-1)/time.Second), 10))
			common.Fail(c, common.NewTooManyRequests("too many requests", nil))
			c.Abort()
			return
		}
		c.Next()
	}
}

// RateLimitIdentity bounds both source-IP and normalized-account attempts without storing raw email addresses in counter keys.
// RateLimitIdentity 同时限制来源 IP 和规范化账号请求次数，且不在计数器键中保存邮箱明文。
func RateLimitIdentity(cache ephemeral.Store, prefix string, ipLimit, accountLimit int64, ipWindow, accountWindow, minimumInterval time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cache == nil || ipLimit < 1 || accountLimit < 1 || ipWindow <= 0 || accountWindow <= 0 {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", nil))
			c.Abort()
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, common.IdentityBodyLimit)
		body, err := io.ReadAll(c.Request.Body)
		if err != nil {
			if common.FailCommon(c, err) {
				c.Abort()
				return
			}
			var sizeError *http.MaxBytesError
			if errors.As(err, &sizeError) {
				common.Fail(c, common.NewTooLarge("request body exceeds the allowed limit", err))
			} else {
				common.Fail(c, common.NewBadRequest("invalid request body", err))
			}
			c.Abort()
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		var request v1.IdentityRateFields
		if err := json.Unmarshal(body, &request); err != nil {
			common.Fail(c, common.NewBadRequest("invalid request body", err))
			c.Abort()
			return
		}
		counters := []ephemeral.Counter{{Key: rateKey(prefix, "ip", SourceIP(c)), Limit: ipLimit, Window: ipWindow}}
		// Login sends identifier while the remaining credential endpoints keep email; either
		// non-empty value feeds the per-account counters so brute-force bounds hold everywhere.
		// 登录发送 identifier，其余凭据端点仍用 email；任一非空值都参与账号维度计数，
		// 使爆破防护在所有端点保持有效。
		account := strings.ToLower(strings.TrimSpace(request.Email))
		if account == "" {
			account = strings.ToLower(strings.TrimSpace(request.Identifier))
		}
		if account != "" {
			counters = append(counters, ephemeral.Counter{Key: rateKey(prefix, "account", account), Limit: accountLimit, Window: accountWindow})
			if minimumInterval > 0 {
				counters = append(counters, ephemeral.Counter{Key: rateKey(prefix, "interval", account), Limit: 1, Window: minimumInterval})
			}
		}
		delay, err := cache.AllowDelay(c.Request.Context(), counters)
		if err != nil {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", err))
			c.Abort()
			return
		}
		if delay > 0 {
			c.Header("Retry-After", strconv.FormatInt(int64((delay+time.Second-1)/time.Second), 10))
			common.Fail(c, common.NewTooManyRequests("too many requests", nil))
			c.Abort()
			return
		}
		c.Next()
	}
}

func rateKey(prefix, kind, value string) string {
	sum := sha256.Sum256([]byte(value))
	return "http:rate:" + prefix + ":" + kind + ":" + hex.EncodeToString(sum[:])
}

// RequirePrincipal rejects a missing or malformed authenticated request identity.
// RequirePrincipal 拒绝缺失或格式错误的已认证请求身份。
func RequirePrincipal(c *gin.Context) (Principal, bool) {
	principal, ok := CurrentPrincipal(c)
	if !ok {
		common.Fail(c, common.NewUnauthorized("authentication required", nil))
		c.Abort()
	}
	return principal, ok
}
