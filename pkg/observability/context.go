package observability

import (
	"context"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type requestKey struct{}
type sourceKey struct{}

// Source carries durable W3C metadata, never business state or credentials.
// Source 携带持久化 W3C 元数据，不含业务状态或凭据。
type Source struct{ Traceparent, Tracestate, RequestID string }

// WithRequestID returns a context carrying the caller-validated request identifier.
// WithRequestID 返回携带调用方已校验请求标识的上下文。
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestKey{}, id)
}

// RequestID returns the request identifier, or an empty string when absent.
// RequestID 返回请求标识；缺失时返回空字符串。
func RequestID(ctx context.Context) string { v, _ := ctx.Value(requestKey{}).(string); return v }

// IDs returns valid trace/span hexadecimal identifiers, or two empty strings.
// IDs 返回有效的 trace/span 十六进制标识；缺失时返回两个空字符串。
func IDs(ctx context.Context) (string, string) {
	sc := trace.SpanContextFromContext(ctx)
	if !sc.IsValid() {
		return "", ""
	}
	return sc.TraceID().String(), sc.SpanID().String()
}

// SourceTraceID returns the enqueue trace linked to an asynchronous attempt.
// SourceTraceID 返回异步尝试关联的入队 trace 标识。
func SourceTraceID(ctx context.Context) string { v, _ := ctx.Value(sourceKey{}).(string); return v }

// Capture serializes the current span using the official W3C propagator for transactional persistence.
// Capture 使用官方 W3C 传播器序列化当前 span，供事务内持久化。
func Capture(ctx context.Context) Source {
	h := propagation.MapCarrier{}
	Propagator.Inject(ctx, h)
	return Source{h.Get("traceparent"), h.Get("tracestate"), RequestID(ctx)}
}

// StartDelivery creates an attempt trace linked to the durable producer context.
// StartDelivery 创建投递尝试追踪，关联持久化的生产者上下文。
func (r *Runtime) StartDelivery(ctx context.Context, source Source) (context.Context, func(error)) {
	parent := Propagator.Extract(context.Background(), propagation.MapCarrier{"traceparent": source.Traceparent, "tracestate": source.Tracestate})
	sc := trace.SpanContextFromContext(parent)
	var opts []trace.SpanStartOption
	if sc.IsValid() {
		opts = append(opts, trace.WithLinks(trace.Link{SpanContext: sc}))
		ctx = context.WithValue(ctx, sourceKey{}, sc.TraceID().String())
	}
	ctx = WithRequestID(ctx, source.RequestID)
	opts = append(opts, trace.WithNewRoot())
	return r.Start(ctx, "notification.delivery", trace.SpanKindConsumer, opts...)
}
