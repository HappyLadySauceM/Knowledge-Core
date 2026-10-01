package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// CacheConfig contains resolved Redis connectivity and pool settings.
// CacheConfig 保存解析后的 Redis 连接与连接池配置。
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

// validate checks Redis connectivity, pool, and timeout settings.
// validate 校验 Redis 连接、连接池和超时设置。
func (c CacheConfig) validate() error {
	var errs []error
	if strings.TrimSpace(c.Host) == "" {
		errs = append(errs, errors.New("cache.host is required"))
	}
	if !validPort(c.Port) {
		errs = append(errs, fmt.Errorf("cache.port must be between 1 and 65535: %d", c.Port))
	}
	if c.DB < 0 {
		errs = append(errs, fmt.Errorf("cache.db cannot be negative: %d", c.DB))
	}
	if c.PoolSize <= 0 || c.MinIdleConns < 0 || c.MinIdleConns > c.PoolSize {
		errs = append(errs, fmt.Errorf("cache pool requires 0 <= min-idle-conns <= pool-size and pool-size > 0: %d/%d", c.MinIdleConns, c.PoolSize))
	}
	for name, duration := range map[string]time.Duration{
		"cache.dial-timeout":  c.DialTimeout,
		"cache.read-timeout":  c.ReadTimeout,
		"cache.write-timeout": c.WriteTimeout,
		"cache.pool-timeout":  c.PoolTimeout,
	} {
		if duration <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive: %s", name, duration))
		}
	}
	return errors.Join(errs...)
}
