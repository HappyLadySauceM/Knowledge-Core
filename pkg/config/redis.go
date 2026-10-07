package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// CacheConfig selects bounded memory state or optional Redis connectivity.
// CacheConfig 选择有界内存状态或可选的 Redis 连接。
type CacheConfig struct {
	Driver       string        `mapstructure:"driver"`
	Capacity     int           `mapstructure:"capacity"`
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

// validate checks the selected temporary-state driver and its resource limits.
// validate 校验所选临时状态驱动及资源边界。
func (c CacheConfig) validate() error {
	if c.Driver == "memory" {
		if c.Capacity < 1 || c.Capacity > 1000000 {
			return errors.New("cache.capacity must be between 1 and 1000000")
		}
		return nil
	}
	if c.Driver != "redis" {
		return errors.New("cache.driver must be memory or redis")
	}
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
