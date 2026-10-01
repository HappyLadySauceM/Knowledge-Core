// Package options binds explicit Cobra overrides to runtime settings.
// Package options 将 Cobra 显式参数绑定到运行时配置。
package options

import (
	"github.com/spf13/cobra"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// Overrides records only flags supplied by the operator on the command line.
// Overrides 仅记录运维人员在命令行中显式指定的参数。
type Overrides struct {
	ConfigPath   string
	HTTPAddress  string
	HTTPPort     int
	DatabaseHost string
	DatabasePort int
	CacheHost    string
	CachePort    int
	LogLevel     string
}

// AddFlags installs narrow, explicit command-line overrides on the root command.
// AddFlags 为根命令添加简洁明确的命令行参数。
//
// Parameters contain the actual Cobra root command. The returned options are populated by its registered flags.
// 参数为实际的 Cobra 根命令；返回对象的字段由已注册的命令行标志填充。
func AddFlags(cmd *cobra.Command) *Overrides {
	o := &Overrides{}
	cmd.Flags().StringVar(&o.ConfigPath, "config", "", "Path to a YAML configuration file")
	cmd.Flags().StringVar(&o.HTTPAddress, "http-address", "", "HTTP bind address")
	cmd.Flags().IntVar(&o.HTTPPort, "http-port", 0, "HTTP listen port")
	cmd.Flags().StringVar(&o.DatabaseHost, "postgres-host", "", "PostgreSQL hostname or IP")
	cmd.Flags().IntVar(&o.DatabasePort, "postgres-port", 0, "PostgreSQL port")
	cmd.Flags().StringVar(&o.CacheHost, "redis-host", "", "Redis hostname or IP")
	cmd.Flags().IntVar(&o.CachePort, "redis-port", 0, "Redis port")
	cmd.Flags().StringVar(&o.LogLevel, "log-level", "", "Structured log level: debug, info, warn, or error")
	return o
}

// Apply updates settings only for flags that were explicitly supplied.
// Apply 只覆盖命令行中明确指定的配置项。
//
// Parameters contain the parsed command and the base configuration. Unchanged flags preserve environment and YAML values.
// 参数为已解析的命令与基础配置；未显式设置的标志会保留环境变量和 YAML 配置。
func (o *Overrides) Apply(cmd *cobra.Command, cfg *options.Config) {
	set := cmd.Flags().Changed
	if set("http-address") {
		cfg.Server.Address = o.HTTPAddress
	}
	if set("http-port") {
		cfg.Server.Port = o.HTTPPort
	}
	if set("postgres-host") {
		cfg.Database.Host = o.DatabaseHost
	}
	if set("postgres-port") {
		cfg.Database.Port = o.DatabasePort
	}
	if set("redis-host") {
		cfg.Cache.Host = o.CacheHost
	}
	if set("redis-port") {
		cfg.Cache.Port = o.CachePort
	}
	if set("log-level") {
		cfg.Logging.Level = o.LogLevel
	}
}
