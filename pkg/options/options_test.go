package options

import (
	"testing"
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// TestDomainDefaultsAndEnvironmentBindings verifies each domain owns typed defaults and env names.
// TestDomainDefaultsAndEnvironmentBindings 验证各域分别管理类型化默认值与环境变量名。
func TestDomainDefaultsAndEnvironmentBindings(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8182")
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "from-env")
	t.Setenv("KNOWLEDGE_CORE_CACHE_POOL_SIZE", "48")
	t.Setenv("KNOWLEDGE_CORE_LOGGING_LEVEL", "debug")
	t.Setenv("KNOWLEDGE_CORE_SWAGGER_ENABLED", "false")

	server := NewServerOptions()
	database := NewPostgreSQLOptions()
	cache := NewRedisOptions()
	logging := NewLoggingOptions()
	swagger := NewSwaggerOptions()
	identity := NewIdentityOptions()
	notification := NewNotificationOptions()
	v := viper.New()
	for _, bind := range []func(*viper.Viper) error{
		server.BindViper,
		database.BindViper,
		cache.BindViper,
		logging.BindViper,
		swagger.BindViper,
		identity.BindViper,
		notification.BindViper,
	} {
		if err := bind(v); err != nil {
			t.Fatalf("bind domain options: %v", err)
		}
	}
	if got := v.GetInt("server.port"); got != 8182 {
		t.Errorf("server port = %d, want environment value 8182", got)
	}
	if got := v.GetString("database.password"); got != "from-env" {
		t.Errorf("database password = %q, want environment value", got)
	}
	if got := v.GetInt("cache.pool-size"); got != 48 {
		t.Errorf("cache pool size = %d, want environment value 48", got)
	}
	if got := v.GetString("logging.level"); got != "debug" {
		t.Errorf("logging level = %q, want environment value debug", got)
	}
	if got := v.GetBool("swagger.enabled"); got {
		t.Error("Swagger remained enabled, want environment value false")
	}
	if got := v.GetDuration("identity.session-idle-ttl"); got != 30*time.Minute {
		t.Errorf("identity idle TTL default = %s, want 30m", got)
	}
	if got := v.GetInt("cache.port"); got != 6380 {
		t.Errorf("cache port default = %d, want 6380", got)
	}
	if got := v.GetInt("notification.worker-count"); got != 4 {
		t.Errorf("notification worker count default = %d, want 4", got)
	}
	if got := v.GetDuration("notification.poll-interval"); got != time.Second {
		t.Errorf("notification poll interval default = %s, want 1s", got)
	}
	if got := v.GetDuration("notification.send-timeout"); got != 10*time.Second {
		t.Errorf("notification send timeout default = %s, want 10s", got)
	}
}

// TestConstructorsKeepDomainDefaults verifies defaults live with each domain option type.
// TestConstructorsKeepDomainDefaults 验证默认值分别由各配置域的 Options 构造器管理。
func TestConstructorsKeepDomainDefaults(t *testing.T) {
	server := NewServerOptions()
	database := NewPostgreSQLOptions()
	cache := NewRedisOptions()
	logging := NewLoggingOptions()
	swagger := NewSwaggerOptions()
	identity := NewIdentityOptions()
	notification := NewNotificationOptions()
	if server.Address != "127.0.0.1" || server.Port != 8081 || server.MaxConcurrentRequests != 256 {
		t.Errorf("HTTP defaults are incorrect: %+v", server)
	}
	if database.Host != "127.0.0.1" || database.Port != 5433 || database.MaxOpenConns != 50 || database.SSLMode != "disable" {
		t.Errorf("PostgreSQL defaults are incorrect: %+v", database)
	}
	if cache.Host != "127.0.0.1" || cache.Port != 6380 || cache.PoolSize != 32 || cache.MinIdleConns != 4 {
		t.Errorf("Redis defaults are incorrect: %+v", cache)
	}
	if logging.Level != "info" || !swagger.Enabled {
		t.Errorf("logging or Swagger defaults are incorrect: logging=%+v swagger=%+v", logging, swagger)
	}
	if identity.Enabled || !identity.CookieSecure || identity.SessionIdleTTL != 30*time.Minute || identity.SessionMaxTTL != 7*24*time.Hour {
		t.Errorf("identity defaults are incorrect: %+v", identity)
	}
	if notification.WorkerCount != 4 || notification.PollInterval != time.Second || notification.SendTimeout != 10*time.Second || notification.MetricsListenAddress != "127.0.0.1:9090" {
		t.Errorf("notification defaults are incorrect: %+v", notification)
	}
}

// TestDomainFlagsBindToConfigurationKeys verifies flag names map to YAML and env keys.
// TestDomainFlagsBindToConfigurationKeys 验证命令行标志映射到 YAML 与环境变量配置键。
func TestDomainFlagsBindToConfigurationKeys(t *testing.T) {
	server := NewServerOptions()
	database := NewPostgreSQLOptions()
	cache := NewRedisOptions()
	logging := NewLoggingOptions()
	swagger := NewSwaggerOptions()
	notification := NewNotificationOptions()
	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	server.AddFlags(fs)
	database.AddFlags(fs)
	cache.AddFlags(fs)
	logging.AddFlags(fs)
	swagger.AddFlags(fs)
	notification.AddFlags(fs)
	if err := fs.Set("http-port", "8183"); err != nil {
		t.Fatalf("set HTTP port: %v", err)
	}
	if err := fs.Set("postgres-port", "5440"); err != nil {
		t.Fatalf("set PostgreSQL port: %v", err)
	}
	if err := fs.Set("redis-port", "6381"); err != nil {
		t.Fatalf("set Redis port: %v", err)
	}
	if err := fs.Set("log-level", "debug"); err != nil {
		t.Fatalf("set log level: %v", err)
	}
	if err := fs.Set("swagger-enabled", "false"); err != nil {
		t.Fatalf("set Swagger flag: %v", err)
	}
	if err := fs.Set("notification-worker-count", "8"); err != nil {
		t.Fatalf("set notification worker count: %v", err)
	}
	if err := fs.Set("notification-poll-interval", "2s"); err != nil {
		t.Fatalf("set notification poll interval: %v", err)
	}

	v := viper.New()
	for _, bind := range []func(*viper.Viper) error{
		server.BindViper, database.BindViper, cache.BindViper, logging.BindViper, swagger.BindViper,
		notification.BindViper,
	} {
		if err := bind(v); err != nil {
			t.Fatalf("bind domain defaults: %v", err)
		}
	}
	for _, bind := range []func(*viper.Viper, *pflag.FlagSet) error{
		server.BindFlags, database.BindFlags, cache.BindFlags, logging.BindFlags, swagger.BindFlags,
		notification.BindFlags,
	} {
		if err := bind(v, fs); err != nil {
			t.Fatalf("bind domain flags: %v", err)
		}
	}
	if got := v.GetInt("server.port"); got != 8183 {
		t.Errorf("server.port = %d, want 8183", got)
	}
	if got := v.GetInt("database.port"); got != 5440 {
		t.Errorf("database.port = %d, want 5440", got)
	}
	if got := v.GetInt("cache.port"); got != 6381 {
		t.Errorf("cache.port = %d, want 6381", got)
	}
	if got := v.GetString("logging.level"); got != "debug" {
		t.Errorf("logging.level = %q, want debug", got)
	}
	if got := v.GetBool("swagger.enabled"); got {
		t.Error("swagger.enabled = true, want false")
	}
	if got := v.GetInt("notification.worker-count"); got != 8 {
		t.Errorf("notification.worker-count = %d, want 8", got)
	}
	if got := v.GetDuration("notification.poll-interval"); got != 2*time.Second {
		t.Errorf("notification.poll-interval = %s, want 2s", got)
	}
}
