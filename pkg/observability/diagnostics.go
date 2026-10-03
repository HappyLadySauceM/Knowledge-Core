package observability

import (
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/go-logr/logr"
	"go.opentelemetry.io/otel"
)

// InstallDiagnostics routes SDK export errors and queue-drop diagnostics only to a rate-limited local logger.
// InstallDiagnostics 将 SDK 导出错误和队列丢弃诊断仅路由到限频本地日志。
func InstallDiagnostics(local *slog.Logger) {
	report := &diagnosticSink{local: local}
	otel.SetErrorHandler(otel.ErrorHandlerFunc(func(err error) { report.write(fmt.Sprintf("%T", err)) }))
	otel.SetLogger(logr.New(report))
}

type diagnosticSink struct {
	local        *slog.Logger
	last         atomic.Int64
	totalDropped atomic.Uint64
}

func (d *diagnosticSink) Init(logr.RuntimeInfo) {}
func (d *diagnosticSink) Enabled(int) bool      { return true }
func (d *diagnosticSink) Info(_ int, _ string, values ...any) {
	for i := 0; i+1 < len(values); i += 2 {
		key, _ := values[i].(string)
		var count uint64
		switch value := values[i+1].(type) {
		case uint32:
			count = uint64(value)
		case uint64:
			count = value
		case int:
			if value > 0 {
				count = uint64(value)
			}
		}
		if key == "dropped" && count > 0 {
			d.write("queue_full")
		}
		if key == "total_dropped" && count > d.totalDropped.Load() {
			d.totalDropped.Store(count)
			d.write("queue_full")
		}
	}
}
func (d *diagnosticSink) Error(err error, _ string, _ ...any) { d.write(fmt.Sprintf("%T", err)) }
func (d *diagnosticSink) WithValues(...any) logr.LogSink      { return d }
func (d *diagnosticSink) WithName(string) logr.LogSink        { return d }
func (d *diagnosticSink) write(reason string) {
	now := time.Now().Unix()
	old := d.last.Load()
	if now-old >= 30 && d.last.CompareAndSwap(old, now) {
		d.local.Warn("telemetry data dropped or export failed", "error_type", reason)
	}
}
