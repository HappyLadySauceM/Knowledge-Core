package options

import (
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// ObservabilityOptions binds restart-only telemetry settings without exposing authentication on flags.
// ObservabilityOptions 绑定需重启的遥测设置，不通过 flag 暴露鉴权信息。
type ObservabilityOptions observability.Config

// NewObservabilityOptions defaults to disabled export and full root sampling when enabled.
// NewObservabilityOptions 默认关闭导出，启用时默认对根追踪全量采样。
func NewObservabilityOptions() ObservabilityOptions {
	return ObservabilityOptions{ServiceName: "knowledge-core", Environment: "development", SampleRatio: 1}
}
func (o *ObservabilityOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "observability.enabled", env: "KNOWLEDGE_CORE_OBSERVABILITY_ENABLED", flag: "observability-enabled", value: o.Enabled, target: &o.Enabled, usage: "Export OTLP telemetry"},
		{key: "observability.service-name", env: "KNOWLEDGE_CORE_OBSERVABILITY_SERVICE_NAME", flag: "observability-service-name", value: o.ServiceName, target: &o.ServiceName, usage: "Telemetry service name"},
		{key: "observability.environment", env: "KNOWLEDGE_CORE_OBSERVABILITY_ENVIRONMENT", flag: "observability-environment", value: o.Environment, target: &o.Environment, usage: "Telemetry environment"},
		{key: "observability.otlp-endpoint", env: "KNOWLEDGE_CORE_OBSERVABILITY_OTLP_ENDPOINT", flag: "observability-otlp-endpoint", value: o.Endpoint, target: &o.Endpoint, usage: "Collector OTLP HTTP base URL"},
		{key: "observability.ca-file", env: "KNOWLEDGE_CORE_OBSERVABILITY_CA_FILE", flag: "observability-ca-file", value: o.CAFile, target: &o.CAFile, usage: "OTLP CA file"},
		{key: "observability.cert-file", env: "KNOWLEDGE_CORE_OBSERVABILITY_CERT_FILE", flag: "observability-cert-file", value: o.CertFile, target: &o.CertFile, usage: "OTLP client certificate file"},
		{key: "observability.key-file", env: "KNOWLEDGE_CORE_OBSERVABILITY_KEY_FILE", value: o.KeyFile, usage: "OTLP client private key file"},
		{key: "observability.sample-ratio", env: "KNOWLEDGE_CORE_OBSERVABILITY_SAMPLE_RATIO", flag: "observability-sample-ratio", value: o.SampleRatio, target: &o.SampleRatio, usage: "Root trace sampling ratio"},
	}
}

// AddFlags registers non-secret telemetry flags on the supplied set.
// AddFlags 在给定集合注册非敏感遥测选项。
func (o *ObservabilityOptions) AddFlags(fs *pflag.FlagSet) { addFlags(fs, o.bindings()) }

// BindViper registers defaults and explicit environment mappings; returns binding errors.
// BindViper 注册默认值和明确的环境映射；返回绑定错误。
func (o *ObservabilityOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags connects registered flags to the supplied configuration source.
// BindFlags 将已注册选项连接到给定配置源。
func (o *ObservabilityOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
