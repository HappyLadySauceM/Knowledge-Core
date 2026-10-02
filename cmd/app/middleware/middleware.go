// Package middleware provides request identifiers, bounded request processing, and safe recovery.
// Package middleware 提供请求标识、有限并发处理与安全的 panic 恢复。
package middleware

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/audit"
)

var safeRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

// RequestID propagates a safe caller ID or generates a cryptographically random ID.
// RequestID 透传有效的调用方标识，或生成安全的随机标识。
//
// It accepts no arguments and returns a Gin handler that sets X-Request-ID on the request and response.
// 无参数；返回读取并校验请求标识、向响应写入 X-Request-ID 的 Gin 中间件。
//
// Example:
//
//	router := gin.New()
//	router.Use(middleware.RequestID())
//
// 示例：
//
//	router := gin.New()
//	router.Use(middleware.RequestID())
func RequestID() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if !safeRequestID.MatchString(requestID) {
			var random [16]byte
			if _, err := rand.Read(random[:]); err != nil {
				requestID = fmt.Sprintf("fallback-%d", time.Now().UnixNano())
			} else {
				requestID = hex.EncodeToString(random[:])
			}
		}
		c.Set("request_id", requestID)
		c.Request = c.Request.WithContext(audit.WithRequestID(c.Request.Context(), requestID))
		c.Writer.Header().Set("X-Request-ID", requestID)
		c.Next()
	}
}

// AccessLog writes the safe method, path, status, duration, and request ID as structured fields.
// AccessLog 以结构化字段记录安全的请求方法、路径、状态、耗时与请求标识。
//
// Parameters contain the logger. The returned Gin handler does not log request headers, query values, or bodies.
// 参数为日志记录器；返回的 Gin 中间件不会记录请求头、查询参数或请求正文。
//
// Example:
//
//	router.Use(middleware.AccessLog(logger))
//
// 示例：
//
//	router.Use(middleware.AccessLog(logger))
func AccessLog(log *slog.Logger) gin.HandlerFunc {
	if log == nil {
		log = slog.Default()
	}
	return func(c *gin.Context) {
		started := time.Now()
		c.Next()
		log.InfoContext(c.Request.Context(), "HTTP request completed",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(started).Milliseconds(),
			"request_id", c.GetString("request_id"),
		)
	}
}

// Recover converts handler panics to a safe JSON 500 and logs a request-correlated stack.
// Recover 将处理器 panic 转为安全的 JSON 500 响应，并记录关联请求的调用栈。
//
// Parameters contain the structured logger. The returned handler hides the panic value from clients and logs.
// 参数为结构化日志记录器；返回的中间件会隐藏 panic 值，不将其写入响应或日志。
//
// Example:
//
//	router.Use(middleware.Recover(logger))
//
// 示例：
//
//	router.Use(middleware.Recover(logger))
func Recover(log *slog.Logger) gin.HandlerFunc {
	if log == nil {
		log = slog.Default()
	}
	return func(c *gin.Context) {
		defer func() {
			if recovered := recover(); recovered != nil {
				log.ErrorContext(c.Request.Context(), "HTTP handler panic",
					"request_id", c.GetString("request_id"),
					"stack", string(debug.Stack()),
				)
				if !c.Writer.Written() {
					common.Fail(c, common.NewInternal("internal server error", fmt.Errorf("HTTP handler panic: %T", recovered)))
				}
				c.Abort()
			}
		}()
		c.Next()
	}
}

// LimitConcurrency admits at most limit business requests without blocking other HTTP workers.
// LimitConcurrency 以非阻塞方式限制同时处理的业务请求数量。
//
// Parameters contain the positive in-flight business request limit. The returned handler immediately returns 503 when full.
// 参数为允许同时处理的业务请求上限；达到上限时返回 503，不阻塞 HTTP 工作线程。
//
// Example:
//
//	router.Use(middleware.LimitConcurrency(256))
//
// 示例：
//
//	router.Use(middleware.LimitConcurrency(256))
func LimitConcurrency(limit int) gin.HandlerFunc {
	var admitted atomic.Int64
	capacity := int64(limit)
	return func(c *gin.Context) {
		if c.Request.URL.Path == "/livez" || c.Request.URL.Path == "/readyz" {
			c.Next()
			return
		}
		for {
			current := admitted.Load()
			if current >= capacity {
				common.Fail(c, common.NewUnavailable("server is busy", nil))
				c.Abort()
				return
			}
			if admitted.CompareAndSwap(current, current+1) {
				break
			}
		}
		defer admitted.Add(-1)
		c.Next()
	}
}

// LimitRequestBody rejects requests whose content exceeds the configured byte limit.
// LimitRequestBody 拒绝超出配置字节上限的请求正文。
//
// Parameters contain the maximum number of bytes. The handler rejects known oversized lengths immediately and wraps streamed bodies.
// 参数为正文允许的最大字节数；已知的超大正文会立即被拒绝，流式读取也受此上限限制。
//
// Example:
//
//	router.Use(middleware.LimitRequestBody(1 << 20))
//
// 示例：
//
//	router.Use(middleware.LimitRequestBody(1 << 20))
func LimitRequestBody(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.ContentLength > maxBytes {
			common.Fail(c, common.NewTooLarge("request body exceeds the allowed limit", nil))
			c.Abort()
			return
		}
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}
