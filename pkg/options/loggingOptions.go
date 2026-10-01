package options

import (
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// LoggingOptions owns logging defaults, flags, and environment bindings.
// LoggingOptions 管理日志默认值、命令行标志与环境变量绑定。
type LoggingOptions struct {
	Level string `mapstructure:"level"`
}

// NewLoggingOptions returns the local logging default.
// NewLoggingOptions 返回本地日志默认值。
func NewLoggingOptions() LoggingOptions {
	return LoggingOptions{Level: "info"}
}

func (o *LoggingOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "logging.level", env: "KNOWLEDGE_CORE_LOGGING_LEVEL", flag: "log-level", usage: "Structured log level: debug, info, warn, or error", value: o.Level, target: &o.Level},
	}
}

// AddFlags registers logging flags on the supplied flag set.
// AddFlags 在指定标志集合上注册日志参数。
func (o *LoggingOptions) AddFlags(fs *pflag.FlagSet) {
	addFlags(fs, o.bindings())
}

// BindViper registers logging defaults and explicit environment variable names.
// BindViper 注册日志默认值与显式环境变量名。
func (o *LoggingOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered logging flags to their configuration keys.
// BindFlags 将已注册的日志标志映射到对应配置键。
func (o *LoggingOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
