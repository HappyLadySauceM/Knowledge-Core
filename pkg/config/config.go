// Package config defines resolved runtime settings and loads them from configured sources.
// Package config 定义解析后的运行时配置，并从已配置的来源读取设置。
package config

import (
	"errors"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
)

// Config collects settings required to start the Knowledge-Core API.
// Config 汇总启动 Knowledge-Core API 所需的运行时配置。
type Config struct {
	Observability observability.Config `mapstructure:"observability"`
	Server        ServerConfig         `mapstructure:"server"`
	Database      DatabaseConfig       `mapstructure:"database"`
	Cache         CacheConfig          `mapstructure:"cache"`
	Identity      IdentityConfig       `mapstructure:"identity"`
	Notification  NotificationConfig   `mapstructure:"notification"`
	Media         MediaConfig          `mapstructure:"media"`
	Agent         AgentConfig          `mapstructure:"agent"`
	Execution     ExecutionConfig      `mapstructure:"execution"`
	Logging       LoggingConfig        `mapstructure:"logging"`
	Swagger       SwaggerConfig        `mapstructure:"swagger"`
}

// SwaggerConfig controls the interactive OpenAPI documentation endpoint.
// SwaggerConfig 控制交互式 OpenAPI 文档端点。
type SwaggerConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// Validate rejects unsafe, malformed, or unbounded runtime settings.
// Validate 拒绝不安全、格式错误或缺少资源上限的运行时配置。
//
// The receiver is validated without being modified. A non-nil error lists every invalid subsystem.
// 本方法只校验接收值，不会修改接收值；错误会列出所有无效子系统。
func (c Config) Validate() error {
	var errs []error
	if err := c.Observability.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Server.validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Database.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Cache.validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Identity.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Notification.Validate(c.Notification.Enabled); err != nil {
		errs = append(errs, err)
	}
	if err := c.Media.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Agent.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Execution.Validate(); err != nil {
		errs = append(errs, err)
	}
	if err := c.Logging.validate(); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}
