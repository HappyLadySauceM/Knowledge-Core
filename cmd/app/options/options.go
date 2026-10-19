// Package options composes application flags and configuration sources.
// Package options 汇总应用程序标志与配置来源。
package options

import (
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	pkgoptions "github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// Options aggregates each configuration domain's source options for the API command.
// Options 汇总 API 命令各配置域的来源选项。
type Options struct {
	Observability pkgoptions.ObservabilityOptions
	ConfigPath    string
	Server        pkgoptions.ServerOptions
	Database      pkgoptions.PostgreSQLOptions
	Cache         pkgoptions.RedisOptions
	Identity      pkgoptions.IdentityOptions
	Notification  pkgoptions.NotificationOptions
	Media         pkgoptions.MediaOptions
	Agent         pkgoptions.AgentOptions
	Execution     pkgoptions.ExecutionOptions
	Logging       pkgoptions.LoggingOptions
	Swagger       pkgoptions.SwaggerOptions
}

// NewOptions constructs an application options value with all domain defaults.
// NewOptions 创建包含各配置域默认值的应用选项。
func NewOptions() *Options {
	return &Options{
		Observability: pkgoptions.NewObservabilityOptions(),
		Server:        pkgoptions.NewServerOptions(),
		Database:      pkgoptions.NewPostgreSQLOptions(),
		Cache:         pkgoptions.NewRedisOptions(),
		Identity:      pkgoptions.NewIdentityOptions(),
		Notification:  pkgoptions.NewNotificationOptions(),
		Media:         pkgoptions.NewMediaOptions(),
		Agent:         pkgoptions.NewAgentOptions(),
		Execution:     pkgoptions.NewExecutionOptions(),
		Logging:       pkgoptions.NewLoggingOptions(),
		Swagger:       pkgoptions.NewSwaggerOptions(),
	}
}

// AddFlags registers the config path and each domain's flags on the root command.
// AddFlags 在根命令上注册配置文件路径和各配置域的标志。
func (o *Options) AddFlags(cmd *cobra.Command) {
	fs := cmd.Flags()
	fs.StringVar(&o.ConfigPath, "config", "", "Path to a YAML configuration file")
	o.Observability.AddFlags(fs)
	o.Server.AddFlags(fs)
	o.Database.AddFlags(fs)
	o.Cache.AddFlags(fs)
	o.Identity.AddFlags(fs)
	o.Notification.AddFlags(fs)
	o.Media.AddFlags(fs)
	o.Logging.AddFlags(fs)
	o.Swagger.AddFlags(fs)
}

// Load creates isolated configuration bindings and returns the validated runtime
// settings together with the Viper instance used. Dynamic configuration sources
// reuse that instance so defaults, environment variables, and flags keep their
// precedence in every later snapshot.
// Load 创建隔离的配置绑定，并返回校验通过的运行时设置以及所使用的 Viper 实例。
// 动态配置源会复用该实例，因此默认值、环境变量与标志的优先级在后续每个快照中
// 都会保持。
func (o *Options) Load(cmd *cobra.Command) (config.Config, *viper.Viper, error) {
	if o == nil || cmd == nil {
		return config.Config{}, nil, errors.New("application options and command are required")
	}
	if cmd.Flags().Changed("config") && strings.TrimSpace(o.ConfigPath) == "" {
		return config.Config{}, nil, errors.New("explicit configuration path cannot be empty")
	}

	v := viper.New()
	fs := cmd.Flags()
	for _, bind := range []func(*viper.Viper) error{
		o.Observability.BindViper,
		o.Server.BindViper,
		o.Database.BindViper,
		o.Cache.BindViper,
		o.Identity.BindViper,
		o.Notification.BindViper,
		o.Media.BindViper,
		o.Agent.BindViper,
		o.Execution.BindViper,
		o.Logging.BindViper,
		o.Swagger.BindViper,
	} {
		if err := bind(v); err != nil {
			return config.Config{}, nil, fmt.Errorf("bind configuration defaults and environment: %w", err)
		}
	}
	if err := o.Observability.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, err
	}
	if err := o.Server.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind HTTP flags: %w", err)
	}
	if err := o.Database.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind PostgreSQL flags: %w", err)
	}
	if err := o.Cache.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind Redis flags: %w", err)
	}
	if err := o.Identity.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind identity flags: %w", err)
	}
	if err := o.Notification.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind notification flags: %w", err)
	}
	if err := o.Logging.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind logging flags: %w", err)
	}
	if err := o.Swagger.BindFlags(v, fs); err != nil {
		return config.Config{}, nil, fmt.Errorf("bind Swagger flags: %w", err)
	}
	cfg, err := config.Load(v, o.ConfigPath)
	if err != nil {
		return config.Config{}, nil, err
	}
	return cfg, v, nil
}

// RuntimeConfig converts constructor defaults into the resolved runtime model.
// RuntimeConfig 将构造器默认值转换为解析后的运行时配置模型。
func (o *Options) RuntimeConfig() config.Config {
	return config.Config{
		Observability: observability.Config(o.Observability),
		Server:        config.ServerConfig(o.Server),
		Database:      config.DatabaseConfig(o.Database),
		Cache:         config.CacheConfig(o.Cache),
		Identity:      config.IdentityConfig(o.Identity),
		Notification:  config.NotificationConfig(o.Notification),
		Media:         config.MediaConfig(o.Media),
		Agent:         config.AgentConfig(o.Agent),
		Execution:     config.ExecutionConfig(o.Execution),
		Logging:       config.LoggingConfig(o.Logging),
		Swagger:       config.SwaggerConfig(o.Swagger),
	}
}
