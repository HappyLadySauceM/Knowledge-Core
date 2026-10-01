package options

import (
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// SwaggerOptions owns Swagger defaults, flags, and environment bindings.
// SwaggerOptions 管理 Swagger 默认值、命令行标志与环境变量绑定。
type SwaggerOptions struct {
	Enabled bool `mapstructure:"enabled"`
}

// NewSwaggerOptions returns the local Swagger default.
// NewSwaggerOptions 返回本地 Swagger 默认值。
func NewSwaggerOptions() SwaggerOptions {
	return SwaggerOptions{Enabled: true}
}

func (o *SwaggerOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "swagger.enabled", env: "KNOWLEDGE_CORE_SWAGGER_ENABLED", flag: "swagger-enabled", usage: "Enable the Swagger UI endpoint", value: o.Enabled, target: &o.Enabled},
	}
}

// AddFlags registers Swagger flags on the supplied flag set.
// AddFlags 在指定标志集合上注册 Swagger 参数。
func (o *SwaggerOptions) AddFlags(fs *pflag.FlagSet) {
	addFlags(fs, o.bindings())
}

// BindViper registers Swagger defaults and explicit environment variable names.
// BindViper 注册 Swagger 默认值与显式环境变量名。
func (o *SwaggerOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered Swagger flags to their configuration keys.
// BindFlags 将已注册的 Swagger 标志映射到对应配置键。
func (o *SwaggerOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
