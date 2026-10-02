package config

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestIdentityConfigRequiresSecureCompleteSettings(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cfg := IdentityConfig{Enabled: true, CookieSecure: true, SessionIdleTTL: 30 * time.Minute, SessionMaxTTL: 7 * 24 * time.Hour, TokenEncryptionKey: key, SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPFrom: "noreply@example.com", WebBaseURL: "https://knowledge.example.com"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid identity configuration rejected: %v", err)
	}
	cfg.CookieSecure = false
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "cookie-secure") {
		t.Fatalf("insecure cookie setting error = %v", err)
	}
	cfg.CookieSecure = true
	cfg.GitHubClientID = "client"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "configured together") {
		t.Fatalf("partial GitHub credentials error = %v", err)
	}
}

// TestConfigValidateChecksEveryRuntimeDomain covers invalid values after source loading.
// TestConfigValidateChecksEveryRuntimeDomain 覆盖配置来源解析后的各运行时域非法值。
func TestConfigValidateChecksEveryRuntimeDomain(t *testing.T) {
	tests := []struct {
		name   string
		update func(*Config)
		want   string
	}{
		{name: "HTTP port", update: func(c *Config) { c.Server.Port = 65536 }, want: "server.port"},
		{name: "trusted proxy", update: func(c *Config) { c.Server.TrustedProxies = []string{"forged-proxy"} }, want: "trusted-proxies"},
		{name: "PostgreSQL pool", update: func(c *Config) { c.Database.MaxOpenConns = 0 }, want: "database pool"},
		{name: "request size", update: func(c *Config) { c.Server.MaxBodyBytes = -1 }, want: "max-body-bytes"},
		{name: "Redis pool", update: func(c *Config) { c.Cache.MinIdleConns = c.Cache.PoolSize + 1 }, want: "cache pool"},
		{name: "PostgreSQL SSL mode", update: func(c *Config) { c.Database.SSLMode = "unsafe" }, want: "ssl-mode"},
		{name: "log level", update: func(c *Config) { c.Logging.Level = "verbose" }, want: "logging.level"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.update(&cfg)
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("validation error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func validConfig() Config {
	return Config{
		Server: ServerConfig{
			Address: "127.0.0.1", Port: 8081, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
			ShutdownTimeout: 15 * time.Second, StartupTimeout: 10 * time.Second,
			HealthCheckTimeout: time.Second, MaxBodyBytes: 1 << 20, MaxConcurrentRequests: 256,
		},
		Database: DatabaseConfig{
			Host: "127.0.0.1", Port: 5433, User: "knowledge_core", Password: "secret",
			Name: "knowledge_core", SSLMode: "disable", MaxIdleConns: 10, MaxOpenConns: 50,
			ConnMaxLifetime: time.Hour, ConnMaxIdleTime: 5 * time.Minute,
		},
		Cache: CacheConfig{
			Host: "127.0.0.1", Port: 6380, PoolSize: 32, MinIdleConns: 4,
			DialTimeout: 2 * time.Second, ReadTimeout: time.Second,
			WriteTimeout: time.Second, PoolTimeout: 2 * time.Second,
		},
		Logging: LoggingConfig{Level: "info"},
		Swagger: SwaggerConfig{Enabled: true},
	}
}
