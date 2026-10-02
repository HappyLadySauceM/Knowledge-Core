// Package audit carries request correlation data into transactional audit records.
// Package audit 在事务审计记录中传递请求关联信息。
package audit

import "context"

type requestIDKey struct{}

// WithRequestID attaches a validated request identifier to a context.
// WithRequestID 将经过校验的请求标识附加到上下文。
func WithRequestID(ctx context.Context, requestID string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, requestID)
}

// RequestID returns the request identifier attached by HTTP middleware.
// RequestID 返回 HTTP 中间件附加的请求标识。
func RequestID(ctx context.Context) string {
	value, _ := ctx.Value(requestIDKey{}).(string)
	return value
}
