package middleware

import (
	"net/http"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// ObserveHTTP binds W3C server spans and bounded route metrics before all rejecting middleware.
// ObserveHTTP 在所有可能拒绝请求的中间件之前绑定 W3C 服务端追踪和有限路由指标。
func ObserveHTTP(runtime *observability.Runtime) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx := observability.Propagator.Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))
		ctx, end := runtime.Start(ctx, "HTTP request", trace.SpanKindServer)
		c.Request = c.Request.WithContext(ctx)
		id, _ := observability.IDs(ctx)
		c.Header("X-Trace-ID", id)
		runtime.Metrics().BeginHTTP(ctx)
		start := time.Now()
		defer func() {
			route := c.FullPath()
			if route == "" {
				route = "unmatched"
			}
			status := c.Writer.Status()
			span := trace.SpanFromContext(ctx)
			span.SetName(c.Request.Method + " " + route)
			span.SetAttributes(attribute.String("http.request.method", c.Request.Method), attribute.String("http.route", route), attribute.Int("http.response.status_code", status))
			runtime.Metrics().EndHTTP(ctx, c.Request.Method, route, status, time.Since(start))
			if status >= http.StatusInternalServerError {
				span.SetStatus(codes.Error, "HTTP request failed")
			}
			end(nil)
		}()
		c.Next()
	}
}
