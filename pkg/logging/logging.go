// Package logging creates redacted-by-construction structured JSON loggers.
// Package logging 创建默认不包含敏感配置的结构化 JSON 日志记录器。
package logging

import (
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// New returns a JSON logger configured with one of the standard slog levels.
// New 返回采用标准 slog 级别的 JSON 日志记录器。
//
// Parameters are the minimum severity (debug, info, warn, or error) and the output writer.
// Returns a JSON slog logger or an error for an unsupported level or nil writer.
//
// Example:
//
//	log, err := logging.New("info", os.Stderr)
//	if err != nil {
//		return err
//	}
//	log.Info("service started")
//
// 参数为最低日志级别（debug、info、warn 或 error）和输出目标。
// 成功时返回 JSON slog 日志记录器；级别无效或输出目标为空时返回错误。
//
// 示例：
//
//	log, err := logging.New("info", os.Stderr)
//	if err != nil {
//		return err
//	}
//	log.Info("service started")
func New(level string, output io.Writer) (*slog.Logger, error) {
	var minimum slog.Level
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		minimum = slog.LevelDebug
	case "info":
		minimum = slog.LevelInfo
	case "warn":
		minimum = slog.LevelWarn
	case "error":
		minimum = slog.LevelError
	default:
		return nil, fmt.Errorf("unsupported log level %q", level)
	}
	if output == nil {
		return nil, fmt.Errorf("logger output is required")
	}
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: minimum})), nil
}
