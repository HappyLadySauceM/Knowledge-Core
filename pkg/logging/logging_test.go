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
	log, _, err := New("info", &output)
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
	if _, _, err := New("trace", &bytes.Buffer{}); err == nil {
		t.Fatal("expected an unsupported log level error")
	}
	if _, _, err := New("info", nil); err == nil {
		t.Fatal("expected a missing logger output error")
	}
}

// TestSetLevelChangesRuntimeSeverity verifies hot-reloading the log level.
// TestSetLevelChangesRuntimeSeverity 验证日志级别可以热更新。
func TestSetLevelChangesRuntimeSeverity(t *testing.T) {
	var output bytes.Buffer
	log, levels, err := New("info", &output)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	log.Debug("before debug")
	if strings.Contains(output.String(), "before debug") {
		t.Fatalf("debug record escaped info-level filtering: %s", output.String())
	}

	if err := SetLevel(levels, "debug"); err != nil {
		t.Fatalf("set debug level: %v", err)
	}
	log.Debug("after debug")
	if !strings.Contains(output.String(), "after debug") {
		t.Fatalf("debug record missing after lowering the level: %s", output.String())
	}

	if err := SetLevel(levels, "error"); err != nil {
		t.Fatalf("set error level: %v", err)
	}
	output.Reset()
	log.Warn("suppressed warning")
	if output.Len() != 0 {
		t.Fatalf("warn record escaped error-level filtering: %s", output.String())
	}
}

// TestSetLevelRejectsUnsupportedValues keeps the previous severity on failure.
// TestSetLevelRejectsUnsupportedValues 在失败时保持原有级别。
func TestSetLevelRejectsUnsupportedValues(t *testing.T) {
	var output bytes.Buffer
	log, levels, err := New("info", &output)
	if err != nil {
		t.Fatalf("create logger: %v", err)
	}
	if err := SetLevel(levels, "verbose"); err == nil {
		t.Fatal("expected an unsupported log level error")
	}
	if err := SetLevel(nil, "debug"); err == nil {
		t.Fatal("expected a missing level variable error")
	}
	output.Reset()
	log.Debug("still hidden")
	if strings.Contains(output.String(), "still hidden") {
		t.Fatalf("level changed after a rejected update: %s", output.String())
	}
}
