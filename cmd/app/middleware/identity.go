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
	"net/url"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

const (
	SessionCookie   = "__Host-kc_session"
	CSRFCookie      = "__Host-kc_csrf"
	PrincipalKey    = "identity_principal"
	OAuthFlowCookie = "__Host-kc_oauth_flow"
)

type Principal struct {
	UserID, Email, DisplayName, SessionID string
	AuthTime                              int64
	CSRFHash                              string
}
type Authenticator interface {
	Authenticate(context.Context, string) (identity.User, identity.Session, error)
	VerifyCSRF(identity.Session, string) bool
}

// IdentityLimiter owns the technical Redis adapter, keeping route registration independent of Redis types.
// IdentityLimiter 管理 Redis 技术适配器，使路由注册不依赖 Redis 类型。
type IdentityLimiter struct{ cache *redis.Client }

func NewIdentityLimiter(cache *redis.Client) *IdentityLimiter { return &IdentityLimiter{cache: cache} }
func (l *IdentityLimiter) Limit(scope string, ipLimit, accountLimit int64, ipWindow, accountWindow, minInterval time.Duration) gin.HandlerFunc {
	return RateLimitIdentity(l.cache, scope, ipLimit, accountLimit, ipWindow, accountWindow, minInterval)
}
func (l *IdentityLimiter) RateLimit(scope string, limit int64, window time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	return RateLimit(l.cache, scope, limit, window, key)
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
// IdentityAuth 校验不透明的 host-only 会话 Cookie，并拒绝已失效的会话。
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
			if errors.Is(err, identity.ErrInvalidToken) || errors.Is(err, identity.ErrNotFound) {
				common.Fail(c, common.NewUnauthorized("authentication required", err))
			} else {
				common.Fail(c, common.NewUnavailable("identity service is temporarily unavailable", err))
			}
			c.Abort()
			return
		}
		c.Set(PrincipalKey, Principal{UserID: user.ID, Email: user.Email, DisplayName: user.DisplayName, SessionID: session.ID, AuthTime: session.AuthTime, CSRFHash: session.CSRFHash})
		c.Next()
	}
}

// SameOriginCSRF requires an exact configured origin and a same-site double-submit token.
// SameOriginCSRF 要求来源与配置的站点 origin 完全相同，并校验双提交令牌。
func SameOriginCSRF(webBaseURL string) gin.HandlerFunc {
	allowed := origin(webBaseURL)
	return func(c *gin.Context) {
		if !unsafeMethod(c.Request.Method) {
			c.Next()
			return
		}
		if allowed == "" || origin(c.GetHeader("Origin")) != allowed {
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

// RateLimit rejects requests when a per-key Redis fixed window is exhausted.
// RateLimit 在指定 Redis 固定窗口额度耗尽时拒绝请求。
func RateLimit(cache *redis.Client, prefix string, limit int64, window time.Duration, key func(*gin.Context) string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if cache == nil || limit < 1 || window <= 0 {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", nil))
			c.Abort()
			return
		}
		value := c.ClientIP()
		if key != nil {
			value = key(c)
		}
		value = strings.TrimSpace(value)
		if value == "" {
			value = c.ClientIP()
		}
		redisKey := rateKey(prefix, "request", value)
		count, err := cache.Eval(c.Request.Context(), "local n=redis.call('INCR',KEYS[1]); if n==1 then redis.call('PEXPIRE',KEYS[1],ARGV[1]) end; return n", []string{redisKey}, window.Milliseconds()).Int64()
		if err != nil {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", err))
			c.Abort()
			return
		}
		if count > limit {
			common.Fail(c, common.NewTooManyRequests("too many requests", nil))
			c.Abort()
			return
		}
		c.Next()
	}
}

// RateLimitIdentity bounds both source-IP and normalized-account attempts without storing email addresses in Redis.
// RateLimitIdentity 同时限制来源 IP 和规范化账号请求次数，且不在 Redis 中保存邮箱明文。
func RateLimitIdentity(cache *redis.Client, prefix string, ipLimit, accountLimit int64, ipWindow, accountWindow, minimumInterval time.Duration) gin.HandlerFunc {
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
		var request struct {
			Email string `json:"email"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			common.Fail(c, common.NewBadRequest("invalid request body", err))
			c.Abort()
			return
		}
		keys := []string{rateKey(prefix, "ip", c.ClientIP())}
		args := []any{ipLimit, ipWindow.Milliseconds()}
		account := strings.ToLower(strings.TrimSpace(request.Email))
		if account != "" {
			keys = append(keys, rateKey(prefix, "account", account))
			args = append(args, accountLimit, accountWindow.Milliseconds())
			if minimumInterval > 0 {
				keys = append(keys, rateKey(prefix, "interval", account))
				args = append(args, 1, minimumInterval.Milliseconds())
			}
		}
		script := `local blocked=0; for i=1,#KEYS do local count=redis.call('INCR',KEYS[i]); if count==1 then redis.call('PEXPIRE',KEYS[i],ARGV[(i-1)*2+2]) end; if count>tonumber(ARGV[(i-1)*2+1]) then blocked=1 end end; return blocked`
		blocked, err := cache.Eval(c.Request.Context(), script, keys, args...).Int64()
		if err != nil {
			common.Fail(c, common.NewUnavailable("request limiter is unavailable", err))
			c.Abort()
			return
		}
		if blocked != 0 {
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
