package observability

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"
)

// TestDiagnosticsStayLocalAndRateLimited prevents secrets and repeated SDK warnings from escaping.
// TestDiagnosticsStayLocalAndRateLimited 防止敏感信息和重复 SDK 告警泄漏。
func TestDiagnosticsStayLocalAndRateLimited(t *testing.T) {
	var output bytes.Buffer
	sink := &diagnosticSink{local: slog.New(slog.NewJSONHandler(&output, nil))}
	sink.Info(8, "exporting spans", "total_dropped", uint32(12), "secret", "password")
	sink.Info(0, "dropped log records", "dropped", uint64(4))
	sink.Error(errors.New("authorization=secret"), "secret message")
	if strings.Count(output.String(), "telemetry data dropped") != 1 || strings.Contains(output.String(), "secret") {
		t.Fatal("diagnostic rate limit or sanitization failed", output.String())
	}
}
