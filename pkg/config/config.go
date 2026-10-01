// Package config loads isolated Viper instances and validates runtime settings.
// Package config 加载独立的 Viper 实例并校验运行时配置。
package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// environmentKeys lists every supported key so AutomaticEnv values are decoded by Unmarshal.
// environmentKeys 列出所有支持的键，确保 Unmarshal 能解码 AutomaticEnv 环境变量。
var environmentKeys = []string{
	"server.address", "server.port", "server.trusted-proxies",
	"server.read-header-timeout", "server.read-timeout", "server.write-timeout", "server.idle-timeout",
	"server.shutdown-timeout", "server.startup-timeout", "server.health-check-timeout",
	"server.max-body-bytes", "server.max-concurrent-requests",
	"database.host", "database.port", "database.user", "database.password", "database.name", "database.ssl-mode",
	"database.max-idle-conns", "database.max-open-conns", "database.conn-max-lifetime", "database.conn-max-idle-time",
	"cache.host", "cache.port", "cache.password", "cache.db", "cache.pool-size", "cache.min-idle-conns",
	"cache.dial-timeout", "cache.read-timeout", "cache.write-timeout", "cache.pool-timeout",
	"logging.level", "swagger.enabled",
}

// Load reads a YAML config file, environment overrides, and development defaults.
// Load 按 YAML 配置、环境变量和开发默认值加载配置。
//
// An empty explicitPath selects configs/config.yaml; that default file may be absent.
// explicitPath 为空时使用 configs/config.yaml；该默认文件允许不存在。
//
// Parameters:
//   - explicitPath: a YAML file path; an explicitly provided missing file is an error.
//
// Returns the validated configuration or an error for invalid input, decoding, or I/O.
//
// Example:
//
//	cfg, err := config.Load("configs/config.yaml")
//	if err != nil {
//		return err
//	}
//	fmt.Println(cfg.Server.Port)
//
// 参数：
//   - explicitPath：YAML 文件路径；显式指定但不存在的文件会返回错误。
//
// 返回校验通过的配置；输入、解码或文件访问失败时返回错误。
//
// 示例：
//
//	cfg, err := config.Load("configs/config.yaml")
//	if err != nil {
//		return err
//	}
//	fmt.Println(cfg.Server.Port)
func Load(explicitPath string) (options.Config, error) {
	cfg, err := load(explicitPath)
	if err != nil {
		return options.Config{}, err
	}
	if err := cfg.Validate(); err != nil {
		return options.Config{}, fmt.Errorf("validate configuration: %w", err)
	}
	return cfg, nil
}

// LoadForDatabase loads shared configuration while validating only PostgreSQL requirements.
// LoadForDatabase 加载共享配置，仅校验 PostgreSQL 使用的配置。
//
// Use this API from schema-management tools that do not connect to Redis or start an HTTP server.
// 仅应在数据库迁移等不连接 Redis 且不启动 HTTP 服务的管理命令中使用。
//
// Parameters use the same optional configuration-file path as Load. Returns the loaded settings or a database configuration error.
// 参数与 Load 使用相同的可选配置文件路径；成功时返回配置，失败时返回数据库配置错误。
func LoadForDatabase(explicitPath string) (options.Config, error) {
	cfg, err := load(explicitPath)
	if err != nil {
		return options.Config{}, err
	}
	if err := cfg.Database.Validate(); err != nil {
		return options.Config{}, fmt.Errorf("validate database configuration: %w", err)
	}
	return cfg, nil
}

// load reads YAML values, environment overrides, and development defaults into a fresh Viper instance.
// load 使用独立的 Viper 实例读取 YAML、环境变量覆盖与开发默认值。
func load(explicitPath string) (options.Config, error) {
	cfg := options.DefaultConfig()
	v := viper.New()
	v.SetConfigType("yaml")
	v.SetEnvPrefix("KNOWLEDGE_CORE")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	bindDefaults(v, cfg)

	configPath := explicitPath
	if configPath == "" {
		configPath = "configs/config.yaml"
	}
	info, statErr := os.Stat(configPath)
	switch {
	case statErr == nil:
		if info.IsDir() {
			return options.Config{}, fmt.Errorf("configuration path is a directory: %s", configPath)
		}
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return options.Config{}, fmt.Errorf("read configuration file: %w", err)
		}
	case errors.Is(statErr, os.ErrNotExist) && explicitPath == "":
		// Environment variables and defaults remain available without a local file.
		// 本地文件缺失时仍可使用环境变量与默认值。
	case statErr != nil:
		return options.Config{}, fmt.Errorf("inspect configuration file: %w", statErr)
	}

	if err := v.Unmarshal(&cfg); err != nil {
		return options.Config{}, fmt.Errorf("decode configuration: %w", err)
	}
	return cfg, nil
}

// bindDefaults registers typed defaults without sharing mutable Viper state.
// bindDefaults 注册类型化的默认值且不共享可变的 Viper 状态。
func bindDefaults(v *viper.Viper, cfg options.Config) {
	defaults := map[string]any{
		"server.address": cfg.Server.Address, "server.port": cfg.Server.Port,
		"server.trusted-proxies":     cfg.Server.TrustedProxies,
		"server.read-header-timeout": cfg.Server.ReadHeaderTimeout, "server.read-timeout": cfg.Server.ReadTimeout,
		"server.write-timeout": cfg.Server.WriteTimeout, "server.idle-timeout": cfg.Server.IdleTimeout,
		"server.shutdown-timeout": cfg.Server.ShutdownTimeout, "server.startup-timeout": cfg.Server.StartupTimeout,
		"server.health-check-timeout": cfg.Server.HealthCheckTimeout,
		"server.max-body-bytes":       cfg.Server.MaxBodyBytes, "server.max-concurrent-requests": cfg.Server.MaxConcurrentRequests,
		"database.host": cfg.Database.Host, "database.port": cfg.Database.Port, "database.user": cfg.Database.User,
		"database.password": cfg.Database.Password, "database.name": cfg.Database.Name, "database.ssl-mode": cfg.Database.SSLMode,
		"database.max-idle-conns": cfg.Database.MaxIdleConns, "database.max-open-conns": cfg.Database.MaxOpenConns,
		"database.conn-max-lifetime": cfg.Database.ConnMaxLifetime, "database.conn-max-idle-time": cfg.Database.ConnMaxIdleTime,
		"cache.host": cfg.Cache.Host, "cache.port": cfg.Cache.Port, "cache.password": cfg.Cache.Password,
		"cache.db": cfg.Cache.DB, "cache.pool-size": cfg.Cache.PoolSize, "cache.min-idle-conns": cfg.Cache.MinIdleConns,
		"cache.dial-timeout": cfg.Cache.DialTimeout, "cache.read-timeout": cfg.Cache.ReadTimeout,
		"cache.write-timeout": cfg.Cache.WriteTimeout, "cache.pool-timeout": cfg.Cache.PoolTimeout,
		"logging.level": cfg.Logging.Level, "swagger.enabled": cfg.Swagger.Enabled,
	}
	for key, value := range defaults {
		v.SetDefault(key, value)
	}
	for _, key := range environmentKeys {
		_ = v.BindEnv(key)
	}
}
