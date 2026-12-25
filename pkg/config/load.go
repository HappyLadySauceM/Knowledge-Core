package config

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/viper"
)

// Load reads and validates settings from a preconfigured, isolated Viper instance.
// Load 使用调用方配置的独立 Viper 实例读取并校验设置。
//
// An empty explicitPath selects configs/config.yaml; that default file may be absent.
// explicitPath 为空时使用 configs/config.yaml；该默认文件允许不存在。
//
// Parameters include the Viper instance with defaults, environment bindings, and flags already registered.
// 参数包括已经注册默认值、环境变量和命令行标志的 Viper 实例。
//
// Returns the validated runtime configuration, or an error for invalid input, decoding, or file access.
// 返回校验通过的运行时配置；输入、解码或文件访问失败时返回错误。
func Load(v *viper.Viper, explicitPath string) (Config, error) {
	if v == nil {
		return Config{}, errors.New("viper instance is required")
	}
	configPath := explicitPath
	if configPath == "" {
		configPath = DefaultConfigPath
	}
	info, statErr := os.Stat(configPath)
	switch {
	case statErr == nil:
		if info.IsDir() {
			return Config{}, fmt.Errorf("configuration path is a directory: %s", configPath)
		}
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return Config{}, fmt.Errorf("read configuration file: %w", err)
		}
	case errors.Is(statErr, os.ErrNotExist) && explicitPath == "":
		// Environment variables and defaults remain available without a local file.
		// 本地配置文件缺失时仍可使用环境变量与默认值。
	case statErr != nil:
		return Config{}, fmt.Errorf("inspect configuration file: %w", statErr)
	}

	// Cap only the default idle timeout. Explicit overrides still go through validation.
	// 仅限制默认闲置期限，显式配置仍按原规则校验。
	if maximum := v.GetDuration("identity.session-max-ttl"); maximum > 0 && maximum < v.GetDuration("identity.session-idle-ttl") {
		v.SetDefault("identity.session-idle-ttl", maximum)
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode configuration: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate configuration: %w", err)
	}
	return cfg, nil
}
