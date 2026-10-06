package config

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"time"
)

// ServerConfig contains resolved HTTP resource limits and timeouts.
// ServerConfig 保存解析后的 HTTP 资源限制与超时配置。
type ServerConfig struct {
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

// validate checks HTTP listener, proxy, resource, and timeout settings.
// validate 校验 HTTP 监听、代理、资源和超时设置。
func (c ServerConfig) validate() error {
	var errs []error
	if strings.TrimSpace(c.Address) == "" {
		errs = append(errs, errors.New("server.address is required"))
	}
	if !validPort(c.Port) {
		errs = append(errs, fmt.Errorf("server.port must be between 1 and 65535: %d", c.Port))
	}
	if c.MaxBodyBytes <= 0 {
		errs = append(errs, fmt.Errorf("server.max-body-bytes must be positive: %d", c.MaxBodyBytes))
	}
	if c.MaxConcurrentRequests <= 0 {
		errs = append(errs, fmt.Errorf("server.max-concurrent-requests must be positive: %d", c.MaxConcurrentRequests))
	}
	for name, duration := range map[string]time.Duration{
		"server.read-header-timeout":  c.ReadHeaderTimeout,
		"server.request-timeout":      c.RequestTimeout,
		"server.read-timeout":         c.ReadTimeout,
		"server.write-timeout":        c.WriteTimeout,
		"server.idle-timeout":         c.IdleTimeout,
		"server.shutdown-timeout":     c.ShutdownTimeout,
		"server.startup-timeout":      c.StartupTimeout,
		"server.health-check-timeout": c.HealthCheckTimeout,
	} {
		if duration <= 0 {
			errs = append(errs, fmt.Errorf("%s must be positive: %s", name, duration))
		}
	}
	if c.RequestTimeout >= c.WriteTimeout {
		errs = append(errs, errors.New("server.request-timeout must be less than server.write-timeout"))
	}
	for _, proxy := range c.TrustedProxies {
		if !validIPOrPrefix(proxy) {
			errs = append(errs, fmt.Errorf("server.trusted-proxies contains an invalid IP or CIDR: %q", proxy))
		}
	}
	return errors.Join(errs...)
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
