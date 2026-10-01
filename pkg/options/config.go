// Package options defines and validates the runtime configuration.
// Package options 定义并校验运行时配置。
package options

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// Config collects settings required to start the Knowledge-Core API.
// Config 汇总启动 Knowledge-Core API 所需的配置。
type Config struct {
	Server   ServerConfig   `mapstructure:"server"`
	Database DatabaseConfig `mapstructure:"database"`
	Cache    CacheConfig    `mapstructure:"cache"`
	Logging  LoggingConfig  `mapstructure:"logging"`
	Swagger  SwaggerConfig  `mapstructure:"swagger"`
}

// ServerConfig bounds HTTP resources and controls server shutdown.
// ServerConfig 限制 HTTP 资源并控制服务停止行为。
type ServerConfig struct {
	Address               string        `mapstructure:"address"`
	Port                  int           `mapstructure:"port"`
	TrustedProxies        []string      `mapstructure:"trusted-proxies"`
	ReadHeaderTimeout     time.Duration `mapstructure:"read-header-timeout"`
	ReadTimeout           time.Duration `mapstructure:"read-timeout"`
	WriteTimeout          time.Duration `mapstructure:"write-timeout"`
	IdleTimeout           time.Duration `mapstructure:"idle-timeout"`
	ShutdownTimeout       time.Duration `mapstructure:"shutdown-timeout"`
	StartupTimeout        time.Duration `mapstructure:"startup-timeout"`
	HealthCheckTimeout    time.Duration `mapstructure:"health-check-timeout"`
	MaxBodyBytes          int64         `mapstructure:"max-body-bytes"`
	MaxConcurrentRequests int           `mapstructure:"max-concurrent-requests"`
}

// DatabaseConfig controls PostgreSQL connectivity and its bounded SQL pool.
// DatabaseConfig 控制 PostgreSQL 连接及其受限的 SQL 连接池。
type DatabaseConfig struct {
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	User            string        `mapstructure:"user"`
	Password        string        `mapstructure:"password"`
	Name            string        `mapstructure:"name"`
	SSLMode         string        `mapstructure:"ssl-mode"`
	MaxIdleConns    int           `mapstructure:"max-idle-conns"`
	MaxOpenConns    int           `mapstructure:"max-open-conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn-max-lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn-max-idle-time"`
}

// CacheConfig controls Redis connectivity and its bounded connection pool.
// CacheConfig 控制 Redis 连接及其受限的连接池。
type CacheConfig struct {
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	Password     string        `mapstructure:"password"`
	DB           int           `mapstructure:"db"`
	PoolSize     int           `mapstructure:"pool-size"`
	MinIdleConns int           `mapstructure:"min-idle-conns"`
	DialTimeout  time.Duration `mapstructure:"dial-timeout"`
	ReadTimeout  time.Duration `mapstructure:"read-timeout"`
	WriteTimeout time.Duration `mapstructure:"write-timeout"`
	PoolTimeout  time.Duration `mapstructure:"pool-timeout"`
}

// LoggingConfig selects the JSON log severity.
// LoggingConfig 选择 JSON 日志级别。
type LoggingConfig struct {
	Level string `mapstructure:"level"`
}

// SwaggerConfig controls the interactive OpenAPI documentation endpoint.
// SwaggerConfig 控制交互式 OpenAPI 文档端点。
type SwaggerConfig struct {
	Enabled bool `mapstructure:"enabled"`
}

// DefaultConfig returns safe development defaults for a local instance.
// DefaultConfig 返回本地开发环境的安全默认配置。
//
// Returns a ready-to-validate configuration with bounded pools, request size, and timeouts.
// 返回具有连接池、请求大小与请求超时上限的有效默认配置。
//
// Example:
//
//	cfg := options.DefaultConfig()
//	err := cfg.Validate()
//	fmt.Println(err == nil)
//
// 示例：
//
//	cfg := options.DefaultConfig()
//	err := cfg.Validate()
//	fmt.Println(err == nil)
func DefaultConfig() Config {
	return Config{
		Server: ServerConfig{
			Address:               "127.0.0.1",
			Port:                  8081,
			ReadHeaderTimeout:     5 * time.Second,
			ReadTimeout:           15 * time.Second,
			WriteTimeout:          30 * time.Second,
			IdleTimeout:           60 * time.Second,
			ShutdownTimeout:       15 * time.Second,
			StartupTimeout:        10 * time.Second,
			HealthCheckTimeout:    time.Second,
			MaxBodyBytes:          1 << 20,
			MaxConcurrentRequests: 256,
		},
		Database: DatabaseConfig{
			Host:            "127.0.0.1",
			Port:            5433,
			User:            "knowledge_core",
			Password:        "knowledge_core_local",
			Name:            "knowledge_core",
			SSLMode:         "disable",
			MaxIdleConns:    10,
			MaxOpenConns:    50,
			ConnMaxLifetime: time.Hour,
			ConnMaxIdleTime: 5 * time.Minute,
		},
		Cache: CacheConfig{
			Host:         "127.0.0.1",
			Port:         6380,
			PoolSize:     32,
			MinIdleConns: 4,
			DialTimeout:  2 * time.Second,
			ReadTimeout:  1 * time.Second,
			WriteTimeout: 1 * time.Second,
			PoolTimeout:  2 * time.Second,
		},
		Logging: LoggingConfig{Level: "info"},
		Swagger: SwaggerConfig{Enabled: true},
	}
}

// Validate rejects unsafe, malformed, or unbounded runtime settings.
// Validate 拒绝不安全、格式错误或缺少资源上限的运行时配置。
//
// The receiver is validated without being modified. A non-nil error lists every invalid subsystem.
// 本方法只校验接收值，不会修改接收值；错误会列出所有无效子系统。
//
// Example:
//
//	err := options.DefaultConfig().Validate()
//	if err != nil {
//		log.Fatal(err)
//	}
//
// 示例：
//
//	err := options.DefaultConfig().Validate()
//	if err != nil {
//		log.Fatal(err)
//	}
func (c Config) Validate() error {
	var errs []error

	if strings.TrimSpace(c.Server.Address) == "" {
		errs = append(errs, errors.New("server.address is required"))
	}
	if !validPort(c.Server.Port) {
		errs = append(errs, fmt.Errorf("server.port must be between 1 and 65535: %d", c.Server.Port))
	}
	if c.Server.MaxBodyBytes <= 0 {
		errs = append(errs, fmt.Errorf("server.max-body-bytes must be positive: %d", c.Server.MaxBodyBytes))
	}
	if c.Server.MaxConcurrentRequests <= 0 {
		errs = append(errs, fmt.Errorf("server.max-concurrent-requests must be positive: %d", c.Server.MaxConcurrentRequests))
	}
	for name, duration := range map[string]time.Duration{
		"server.read-header-timeout":  c.Server.ReadHeaderTimeout,
		"server.read-timeout":         c.Server.ReadTimeout,
		"server.write-timeout":        c.Server.WriteTimeout,
		"server.idle-timeout":         c.Server.IdleTimeout,
		"server.shutdown-timeout":     c.Server.ShutdownTimeout,
		"server.startup-timeout":      c.Server.StartupTimeout,
		"server.health-check-timeout": c.Server.HealthCheckTimeout,
	} {
		if duration <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive: %s", name, duration))
		}
	}
	for _, proxy := range c.Server.TrustedProxies {
		if !validIPOrPrefix(proxy) {
			errs = append(errs, fmt.Errorf("server.trusted-proxies contains an invalid IP or CIDR: %q", proxy))
		}
	}

	if err := c.Database.Validate(); err != nil {
		errs = append(errs, err)
	}

	if strings.TrimSpace(c.Cache.Host) == "" {
		errs = append(errs, errors.New("cache.host is required"))
	}
	if !validPort(c.Cache.Port) {
		errs = append(errs, fmt.Errorf("cache.port must be between 1 and 65535: %d", c.Cache.Port))
	}
	if c.Cache.DB < 0 {
		errs = append(errs, fmt.Errorf("cache.db cannot be negative: %d", c.Cache.DB))
	}
	if c.Cache.PoolSize <= 0 || c.Cache.MinIdleConns < 0 || c.Cache.MinIdleConns > c.Cache.PoolSize {
		errs = append(errs, fmt.Errorf("cache pool requires 0 <= min-idle-conns <= pool-size and pool-size > 0: %d/%d", c.Cache.MinIdleConns, c.Cache.PoolSize))
	}
	for name, duration := range map[string]time.Duration{
		"cache.dial-timeout":  c.Cache.DialTimeout,
		"cache.read-timeout":  c.Cache.ReadTimeout,
		"cache.write-timeout": c.Cache.WriteTimeout,
		"cache.pool-timeout":  c.Cache.PoolTimeout,
	} {
		if duration <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive: %s", name, duration))
		}
	}

	switch strings.ToLower(c.Logging.Level) {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("logging.level must be debug, info, warn, or error: %q", c.Logging.Level))
	}
	return errors.Join(errs...)
}

// Validate checks a PostgreSQL config independently of API and cache settings.
// Validate 独立校验 PostgreSQL 配置，不依赖 API 或缓存设置。
//
// Returns a joined error for missing connection details, invalid ports, TLS modes, pool bounds, or lifetimes.
// 缺少连接设置、端口、TLS 模式、连接池边界或连接寿命无效时返回汇总错误。
func (c DatabaseConfig) Validate() error {
	var errs []error
	if strings.TrimSpace(c.Host) == "" || strings.TrimSpace(c.User) == "" || strings.TrimSpace(c.Name) == "" {
		errs = append(errs, errors.New("database.host, database.user, and database.name are required"))
	}
	if !validPort(c.Port) {
		errs = append(errs, fmt.Errorf("database.port must be between 1 and 65535: %d", c.Port))
	}
	switch c.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		errs = append(errs, fmt.Errorf("database.ssl-mode is invalid: %q", c.SSLMode))
	}
	if c.MaxOpenConns <= 0 || c.MaxIdleConns < 0 || c.MaxIdleConns > c.MaxOpenConns {
		errs = append(errs, fmt.Errorf("database pool requires 0 <= max-idle-conns <= max-open-conns and max-open-conns > 0: %d/%d", c.MaxIdleConns, c.MaxOpenConns))
	}
	if c.ConnMaxLifetime <= 0 || c.ConnMaxIdleTime <= 0 {
		errs = append(errs, errors.New("database connection lifetime settings must be positive"))
	}
	return errors.Join(errs...)
}

// validPort reports whether port is a usable TCP port.
// validPort 判断端口是否为可用的 TCP 端口。
func validPort(port int) bool {
	return port >= 1 && port <= 65535
}

// validIPOrPrefix accepts the exact forms understood by the Gin proxy parser.
// validIPOrPrefix 接受 Gin 代理解析器能够识别的 IP 与 CIDR 格式。
func validIPOrPrefix(value string) bool {
	if strings.Contains(value, "/") {
		_, err := netip.ParsePrefix(value)
		return err == nil
	}
	return net.ParseIP(value) != nil
}
