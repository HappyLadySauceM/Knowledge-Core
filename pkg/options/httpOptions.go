package options

import (
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// ServerOptions owns HTTP defaults, flags, and environment bindings.
// ServerOptions 管理 HTTP 默认值、命令行标志与环境变量绑定。
type ServerOptions struct {
	Address               string        `mapstructure:"address"`
	Port                  int           `mapstructure:"port"`
	TrustedProxies        []string      `mapstructure:"trusted-proxies"`
	ReadHeaderTimeout     time.Duration `mapstructure:"read-header-timeout"`
	RequestTimeout        time.Duration `mapstructure:"request-timeout"`
	ReadTimeout           time.Duration `mapstructure:"read-timeout"`
	WriteTimeout          time.Duration `mapstructure:"write-timeout"`
	IdleTimeout           time.Duration `mapstructure:"idle-timeout"`
	ShutdownTimeout       time.Duration `mapstructure:"shutdown-timeout"`
	StartupTimeout        time.Duration `mapstructure:"startup-timeout"`
	HealthCheckTimeout    time.Duration `mapstructure:"health-check-timeout"`
	MaxBodyBytes          int64         `mapstructure:"max-body-bytes"`
	MaxConcurrentRequests int           `mapstructure:"max-concurrent-requests"`
}

// NewServerOptions returns HTTP defaults for local development.
// NewServerOptions 返回本地开发环境的 HTTP 默认值。
func NewServerOptions() ServerOptions {
	return ServerOptions{
		Address:               "127.0.0.1",
		Port:                  8081,
		ReadHeaderTimeout:     5 * time.Second,
		RequestTimeout:        15 * time.Second,
		ReadTimeout:           15 * time.Second,
		WriteTimeout:          30 * time.Second,
		IdleTimeout:           60 * time.Second,
		ShutdownTimeout:       15 * time.Second,
		StartupTimeout:        10 * time.Second,
		HealthCheckTimeout:    time.Second,
		MaxBodyBytes:          1 << 20,
		MaxConcurrentRequests: 256,
	}
}

func (o *ServerOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "server.address", env: "KNOWLEDGE_CORE_SERVER_ADDRESS", flag: "http-address", usage: "HTTP bind address", value: o.Address, target: &o.Address},
		{key: "server.port", env: "KNOWLEDGE_CORE_SERVER_PORT", flag: "http-port", usage: "HTTP listen port", value: o.Port, target: &o.Port},
		{key: "server.trusted-proxies", env: "KNOWLEDGE_CORE_SERVER_TRUSTED_PROXIES", flag: "http-trusted-proxies", usage: "Trusted proxy IPs or CIDRs", value: o.TrustedProxies, target: &o.TrustedProxies},
		{key: "server.read-header-timeout", env: "KNOWLEDGE_CORE_SERVER_READ_HEADER_TIMEOUT", flag: "http-read-header-timeout", usage: "HTTP read-header timeout", value: o.ReadHeaderTimeout, target: &o.ReadHeaderTimeout},
		{key: "server.request-timeout", env: "KNOWLEDGE_CORE_SERVER_REQUEST_TIMEOUT", flag: "http-request-timeout", usage: "Business request deadline", value: o.RequestTimeout, target: &o.RequestTimeout},
		{key: "server.read-timeout", env: "KNOWLEDGE_CORE_SERVER_READ_TIMEOUT", flag: "http-read-timeout", usage: "HTTP read timeout", value: o.ReadTimeout, target: &o.ReadTimeout},
		{key: "server.write-timeout", env: "KNOWLEDGE_CORE_SERVER_WRITE_TIMEOUT", flag: "http-write-timeout", usage: "HTTP write timeout", value: o.WriteTimeout, target: &o.WriteTimeout},
		{key: "server.idle-timeout", env: "KNOWLEDGE_CORE_SERVER_IDLE_TIMEOUT", flag: "http-idle-timeout", usage: "HTTP idle timeout", value: o.IdleTimeout, target: &o.IdleTimeout},
		{key: "server.shutdown-timeout", env: "KNOWLEDGE_CORE_SERVER_SHUTDOWN_TIMEOUT", flag: "http-shutdown-timeout", usage: "Graceful HTTP shutdown timeout", value: o.ShutdownTimeout, target: &o.ShutdownTimeout},
		{key: "server.startup-timeout", env: "KNOWLEDGE_CORE_SERVER_STARTUP_TIMEOUT", flag: "http-startup-timeout", usage: "Dependency startup timeout", value: o.StartupTimeout, target: &o.StartupTimeout},
		{key: "server.health-check-timeout", env: "KNOWLEDGE_CORE_SERVER_HEALTH_CHECK_TIMEOUT", flag: "http-health-check-timeout", usage: "Readiness dependency check timeout", value: o.HealthCheckTimeout, target: &o.HealthCheckTimeout},
		{key: "server.max-body-bytes", env: "KNOWLEDGE_CORE_SERVER_MAX_BODY_BYTES", flag: "http-max-body-bytes", usage: "Maximum HTTP request body size in bytes", value: o.MaxBodyBytes, target: &o.MaxBodyBytes},
		{key: "server.max-concurrent-requests", env: "KNOWLEDGE_CORE_SERVER_MAX_CONCURRENT_REQUESTS", flag: "http-max-concurrent-requests", usage: "Maximum concurrent business requests", value: o.MaxConcurrentRequests, target: &o.MaxConcurrentRequests},
	}
}

// AddFlags registers HTTP flags on the supplied flag set.
// AddFlags 在指定标志集合上注册 HTTP 参数。
func (o *ServerOptions) AddFlags(fs *pflag.FlagSet) {
	addFlags(fs, o.bindings())
}

// BindViper registers HTTP defaults and explicit environment variable names.
// BindViper 注册 HTTP 默认值与显式环境变量名。
func (o *ServerOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered HTTP flags to their configuration keys.
// BindFlags 将已注册的 HTTP 标志映射到对应配置键。
func (o *ServerOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
