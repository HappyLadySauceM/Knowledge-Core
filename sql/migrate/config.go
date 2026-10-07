package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/viper"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// loadDatabaseConfig reads only the PostgreSQL domain for this standalone migration command.
// loadDatabaseConfig 仅为独立迁移命令读取 PostgreSQL 配置域。
func loadDatabaseConfig(explicitPath string) (config.DatabaseConfig, error) {
	v := viper.New()
	databaseOptions := options.NewPostgreSQLOptions()
	databaseOptions.Driver = "postgres"
	if err := databaseOptions.BindViper(v); err != nil {
		return config.DatabaseConfig{}, fmt.Errorf("bind PostgreSQL defaults and environment: %w", err)
	}

	configPath := explicitPath
	if configPath == "" {
		configPath = "configs/config.yaml"
	}
	info, statErr := os.Stat(configPath)
	switch {
	case statErr == nil:
		if info.IsDir() {
			return config.DatabaseConfig{}, fmt.Errorf("configuration path is a directory: %s", configPath)
		}
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return config.DatabaseConfig{}, fmt.Errorf("read configuration file: %w", err)
		}
	case errors.Is(statErr, os.ErrNotExist) && explicitPath == "":
		// Environment variables and PostgreSQL defaults remain available without a local file.
		// 本地配置文件缺失时仍可使用环境变量与 PostgreSQL 默认值。
	case statErr != nil:
		return config.DatabaseConfig{}, fmt.Errorf("inspect configuration file: %w", statErr)
	}

	var runtimeConfig struct {
		Database config.DatabaseConfig `mapstructure:"database"`
	}
	if err := v.Unmarshal(&runtimeConfig); err != nil {
		return config.DatabaseConfig{}, fmt.Errorf("decode PostgreSQL configuration: %w", err)
	}
	cfg := runtimeConfig.Database
	if cfg.Driver != "postgres" {
		return config.DatabaseConfig{}, errors.New("standalone migration command requires database.driver=postgres; SQLite migrations run during application startup")
	}
	if err := cfg.Validate(); err != nil {
		return config.DatabaseConfig{}, fmt.Errorf("validate PostgreSQL configuration: %w", err)
	}
	return cfg, nil
}
