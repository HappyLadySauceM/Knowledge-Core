// Package logging creates redacted-by-construction structured JSON loggers.
// Package logging 创建默认不包含敏感配置的结构化 JSON 日志记录器。
package logging

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"log/slog"
)

// New returns a JSON logger plus the level variable that controls it, so the
// minimum severity can be adjusted at runtime without rebuilding the logger.
// New 返回 JSON 日志记录器以及控制它的级别变量，因此运行时可以调整最低日志级别
// 而无需重建日志记录器。
//
// Parameters are the initial minimum severity (debug, info, warn, or error) and
// the output writer. Returns the logger, its level variable, and an error for an
// unsupported level or nil writer.
// 参数为初始最低级别（debug、info、warn 或 error）和输出目标。返回日志记录器、
// 其级别变量，以及级别无效或输出目标为空时的错误。
//
// Example:
//
//	log, levels, err := logging.New("info", os.Stderr)
//	if err != nil {
//		return err
//	}
//	log.Info("service started")
//	if err := logging.SetLevel(levels, "debug"); err != nil {
//		return err
//	}
//
// 示例：
//
//	log, levels, err := logging.New("info", os.Stderr)
//	if err != nil {
//		return err
//	}
//	log.Info("service started")
//	if err := logging.SetLevel(levels, "debug"); err != nil {
//		return err
//	}
func New(level string, output io.Writer) (*slog.Logger, *slog.LevelVar, error) {
	minimum, err := ParseLevel(level)
	if err != nil {
		return nil, nil, err
	}
	if output == nil {
		return nil, nil, errors.New("logger output is required")
	}
	levels := new(slog.LevelVar)
	levels.Set(minimum)
	return slog.New(slog.NewJSONHandler(output, &slog.HandlerOptions{Level: levels})), levels, nil
}

// ParseLevel converts one of the four supported severities into a slog level.
// ParseLevel 将四种受支持的级别之一转换为 slog 级别。
func ParseLevel(level string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("unsupported log level %q", level)
	}
}

// SetLevel applies a new minimum severity to a logger created by New. It
// validates before assigning, so a rejected configuration change leaves the
// previous severity untouched.
// SetLevel 为 New 创建的日志记录器设置新的最低级别。它会先校验再赋值，因此被拒绝
// 的配置变更不会影响原有级别。
func SetLevel(levels *slog.LevelVar, level string) error {
	if levels == nil {
		return errors.New("log level variable is required")
	}
	minimum, err := ParseLevel(level)
	if err != nil {
		return err
	}
	levels.Set(minimum)
	return nil
}
