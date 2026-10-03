package logging

import (
	"context"
	"errors"
	"log/slog"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	logapi "go.opentelemetry.io/otel/log"
)

type correlatedHandler struct{ local, remote slog.Handler }

// Correlate preserves the local logger and its live level while forwarding records to bounded OTLP processing.
// Correlate 保留本地日志和动态级别，将记录转发到有界 OTLP 处理器。
func Correlate(local *slog.Logger, provider logapi.LoggerProvider) *slog.Logger {
	return slog.New(correlatedHandler{local.Handler(), otelslog.NewHandler("knowledge-core", otelslog.WithLoggerProvider(provider))})
}
func (h correlatedHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.local.Enabled(ctx, level)
}
func (h correlatedHandler) Handle(ctx context.Context, r slog.Record) error {
	id, span := observability.IDs(ctx)
	if id != "" {
		r.AddAttrs(slog.String("trace_id", id), slog.String("span_id", span))
	}
	if v := observability.RequestID(ctx); v != "" {
		r.AddAttrs(slog.String("request_id", v))
	}
	if v := observability.SourceTraceID(ctx); v != "" {
		r.AddAttrs(slog.String("source_trace_id", v))
	}
	return errors.Join(h.local.Handle(ctx, r.Clone()), h.remote.Handle(ctx, r.Clone()))
}
func (h correlatedHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return correlatedHandler{h.local.WithAttrs(attrs), h.remote.WithAttrs(attrs)}
}
func (h correlatedHandler) WithGroup(name string) slog.Handler {
	return correlatedHandler{h.local.WithGroup(name), h.remote.WithGroup(name)}
}
