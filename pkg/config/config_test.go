package config

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestIdentityConfigRequiresSecureCompleteSettings(t *testing.T) {
	cfg := IdentityConfig{Enabled: true, CookieSecure: true, SessionIdleTTL: 30 * time.Minute, SessionMaxTTL: 7 * 24 * time.Hour, WebBaseURL: "https://knowledge.example.com"}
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

func TestIdentityConfigAllowsWildcardWebOrigin(t *testing.T) {
	cfg := IdentityConfig{Enabled: true, CookieSecure: true, SessionIdleTTL: time.Minute, SessionMaxTTL: time.Hour, WebBaseURL: "*"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("wildcard web origin rejected: %v", err)
	}
}

func TestIdentityConfigRejectsUnusableOriginsAndSubsecondSessions(t *testing.T) {
	base := IdentityConfig{Enabled: true, CookieSecure: true, SessionIdleTTL: time.Minute, SessionMaxTTL: time.Hour, WebBaseURL: "https://example.com"}
	for _, value := range []string{"ftp://localhost", "https://user:private-secret@example.com", "https://example.com?token=private-secret", "https://example.com/#fragment"} {
		cfg := base
		cfg.WebBaseURL = value
		if err := cfg.Validate(); err == nil {
			t.Error("unusable or unsafe web origin accepted")
		} else if strings.Contains(err.Error(), "private-secret") {
			t.Error("configuration secret appeared in error")
		}
	}
	cfg := base
	cfg.SessionIdleTTL = 500 * time.Millisecond
	cfg.SessionMaxTTL = 500 * time.Millisecond
	if err := cfg.Validate(); err == nil {
		t.Error("subsecond session TTL accepted despite second precision storage")
	}
	for _, callback := range []string{"https://user:private-secret@example.com/callback", "https://example.com/callback#fragment"} {
		cfg := base
		cfg.GitHubClientID = "client"
		cfg.GitHubSecret = "secret"
		cfg.GitHubCallback = callback
		if err := cfg.Validate(); err == nil {
			t.Error("unsafe OAuth callback accepted")
		}
	}
}

func TestNotificationConfigRequiresSecureCompleteSettings(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	cfg := NotificationConfig{
		SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPPassword: "secret", SMTPFrom: "noreply@example.com", PayloadEncryptionKey: key,
		WorkerCount: 4, PollInterval: time.Second, SendTimeout: 10 * time.Second,
	}
	if err := cfg.Validate(true); err != nil {
		t.Fatalf("valid notification configuration rejected: %v", err)
	}
	cfg.SMTPPassword = ""
	if err := cfg.Validate(true); err == nil || !strings.Contains(err.Error(), "required unless") {
		t.Fatalf("missing SMTP credentials error = %v", err)
	}
	cfg.SMTPUsername = ""
	cfg.SMTPAllowUnauthenticated = true
	if err := cfg.Validate(true); err != nil {
		t.Fatalf("explicit unauthenticated relay configuration rejected: %v", err)
	}
	cfg.SMTPPassword = "secret"
	if err := cfg.Validate(true); err == nil || !strings.Contains(err.Error(), "must be empty") {
		t.Fatalf("credentials with unauthenticated relay error = %v", err)
	}
	if err := (NotificationConfig{}).Validate(false); err != nil {
		t.Fatalf("disabled identity unexpectedly requires notification settings: %v", err)
	}
}

func TestNotificationRuntimeSettingsAreBoundedAndPrivate(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	base := NotificationConfig{
		SMTPHost: "smtp.example.com", SMTPPort: 587, SMTPUsername: "mailer", SMTPPassword: "secret", SMTPFrom: "noreply@example.com", PayloadEncryptionKey: key,
		WorkerCount: 4, PollInterval: time.Second, SendTimeout: 10 * time.Second,
	}
	if err := base.Validate(true); err != nil {
		t.Fatalf("valid notification runtime settings rejected: %v", err)
	}
	tests := []struct {
		name   string
		update func(*NotificationConfig)
	}{
		{name: "zero workers", update: func(c *NotificationConfig) { c.WorkerCount = 0 }},
		{name: "too many workers", update: func(c *NotificationConfig) { c.WorkerCount = 33 }},
		{name: "poll interval below minimum", update: func(c *NotificationConfig) { c.PollInterval = 99 * time.Millisecond }},
		{name: "poll interval above maximum", update: func(c *NotificationConfig) { c.PollInterval = 31 * time.Second }},
		{name: "send timeout below minimum", update: func(c *NotificationConfig) { c.SendTimeout = time.Second - time.Nanosecond }},
		{name: "send timeout above maximum", update: func(c *NotificationConfig) { c.SendTimeout = time.Minute + time.Nanosecond }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := base
			test.update(&cfg)
			if err := cfg.Validate(true); err == nil {
				t.Fatal("invalid notification runtime settings were accepted")
			}
		})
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
			RequestTimeout: 15 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: time.Minute,
			ShutdownTimeout: 15 * time.Second, StartupTimeout: 10 * time.Second,
			HealthCheckTimeout: time.Second, MaxBodyBytes: 1 << 20, MaxConcurrentRequests: 256,
		},
		Database: DatabaseConfig{Driver: "postgres",
			Host: "127.0.0.1", Port: 5433, User: "knowledge_core", Password: "secret",
			Name: "knowledge_core", SSLMode: "disable", MaxIdleConns: 10, MaxOpenConns: 50,
			ConnMaxLifetime: time.Hour, ConnMaxIdleTime: 5 * time.Minute,
		},
		Cache: CacheConfig{Driver: "redis",
			Host: "127.0.0.1", Port: 6380, PoolSize: 32, MinIdleConns: 4,
			DialTimeout: 2 * time.Second, ReadTimeout: time.Second,
			WriteTimeout: time.Second, PoolTimeout: 2 * time.Second,
		},
		Logging: LoggingConfig{Level: "info"},
		Swagger: SwaggerConfig{Enabled: true},
	}
}

func TestRequestTimeoutValidation(t *testing.T) {
	for _, duration := range []time.Duration{0, -time.Second, 30 * time.Second, 31 * time.Second} {
		cfg := validConfig()
		cfg.Server.RequestTimeout = duration
		if err := cfg.Validate(); err == nil {
			t.Fatalf("accepted request timeout %s", duration)
		}
	}
}
