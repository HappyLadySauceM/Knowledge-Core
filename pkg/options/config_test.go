package options

import (
	"strings"
	"testing"
)

// TestDefaultConfigIsValid verifies the documented local defaults form a usable config.
// TestDefaultConfigIsValid 验证文档中的本地默认配置有效。
func TestDefaultConfigIsValid(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default configuration: %v", err)
	}
	if cfg.Server.Port != 8081 || cfg.Database.Port != 5433 || cfg.Cache.Port != 6380 {
		t.Fatalf("development ports unexpectedly changed: HTTP=%d PostgreSQL=%d Redis=%d", cfg.Server.Port, cfg.Database.Port, cfg.Cache.Port)
	}
}

// TestValidateRejectsUnsafeBoundaries exercises ports, proxy CIDRs, pool limits, and timeouts.
// TestValidateRejectsUnsafeBoundaries 覆盖端口、代理 CIDR、连接池上限与超时校验。
func TestValidateRejectsUnsafeBoundaries(t *testing.T) {
	tests := []struct {
		name   string
		update func(*Config)
		want   string
	}{
		{name: "invalid HTTP port", update: func(c *Config) { c.Server.Port = 65536 }, want: "server.port"},
		{name: "invalid proxy", update: func(c *Config) { c.Server.TrustedProxies = []string{"forged-proxy"} }, want: "trusted-proxies"},
		{name: "unbounded SQL pool", update: func(c *Config) { c.Database.MaxOpenConns = 0 }, want: "database pool"},
		{name: "negative request size", update: func(c *Config) { c.Server.MaxBodyBytes = -1 }, want: "max-body-bytes"},
		{name: "Redis pool capacity", update: func(c *Config) { c.Cache.MinIdleConns = c.Cache.PoolSize + 1 }, want: "cache pool"},
		{name: "invalid SSL mode", update: func(c *Config) { c.Database.SSLMode = "unsafe" }, want: "ssl-mode"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := DefaultConfig()
			tc.update(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validation error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}
