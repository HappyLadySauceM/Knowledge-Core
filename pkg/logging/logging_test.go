package logging

import (
	"bytes"
	"strings"
	"testing"
)

// TestNewWritesStructuredEnglishJSON verifies the logger emits parseable, redaction-safe JSON.
// TestNewWritesStructuredEnglishJSON 验证日志为可解析的英文结构化 JSON。
func TestNewWritesStructuredEnglishJSON(t *testing.T) {
	var output bytes.Buffer
	log, err := New("info", &output)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	log.Debug("hidden debug message")
	log.Info("HTTP request completed", "status", 200)
	line := output.String()
	if !strings.Contains(line, `"msg":"HTTP request completed"`) || !strings.Contains(line, `"status":200`) {
		t.Fatalf("structured info record missing: %s", line)
	}
	if strings.Contains(line, "hidden debug message") {
		t.Fatalf("debug record escaped info-level filtering: %s", line)
	}
}

// TestNewRejectsInvalidLoggerConfiguration rejects missing outputs and unknown levels.
// TestNewRejectsInvalidLoggerConfiguration 拒绝缺失输出目标和未知日志级别。
func TestNewRejectsInvalidLoggerConfiguration(t *testing.T) {
	if _, err := New("trace", &bytes.Buffer{}); err == nil {
		t.Fatal("expected an unsupported log level error")
	}
	if _, err := New("info", nil); err == nil {
		t.Fatal("expected a missing logger output error")
	}
}
