package config

import (
	"fmt"
	"strings"
)

// LoggingConfig contains the resolved structured log severity.
// LoggingConfig 保存解析后的结构化日志级别。
type LoggingConfig struct {
	Level string `mapstructure:"level"`
}

// validate checks the configured log severity.
// validate 校验配置的日志级别。
func (c LoggingConfig) validate() error {
	switch strings.ToLower(c.Level) {
	case "debug", "info", "warn", "error":
		return nil
	default:
		return fmt.Errorf("logging.level must be debug, info, warn, or error: %q", c.Level)
	}
}
