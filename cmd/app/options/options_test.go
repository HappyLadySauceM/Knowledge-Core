package options

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

// TestLoadHonorsDefaultsYAMLEnvironmentAndExplicitFlags verifies source precedence.
// TestLoadHonorsDefaultsYAMLEnvironmentAndExplicitFlags 验证默认值、YAML、环境变量和显式标志的优先级。
func TestLoadHonorsDefaultsYAMLEnvironmentAndExplicitFlags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  port: 8181\ndatabase:\n  password: yaml-secret\nswagger:\n  enabled: false\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8282")
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "environment-secret")

	cmd, opts := newCommand()
	setFlag(t, cmd, "config", path)
	setFlag(t, cmd, "http-port", "8383")
	setFlag(t, cmd, "log-level", "debug")
	cfg, settings, err := opts.Load(cmd)
	if err != nil {
		t.Fatalf("load configuration: %v", err)
	}
	if settings == nil {
		t.Fatal("viper instance was not returned for dynamic configuration sources")
	}
	if cfg.Server.Port != 8383 {
		t.Errorf("HTTP port = %d, want explicit flag 8383", cfg.Server.Port)
	}
	if cfg.Database.Password != "environment-secret" {
		t.Errorf("database password = %q, want environment value", cfg.Database.Password)
	}
	if cfg.Logging.Level != "debug" {
		t.Errorf("logging level = %q, want explicit flag debug", cfg.Logging.Level)
	}
	if cfg.Swagger.Enabled {
		t.Error("Swagger remained enabled, want YAML value false")
	}
	if cfg.Cache.Port != 6380 || cfg.Server.ReadHeaderTimeout.String() != "5s" {
		t.Errorf("defaults were not preserved: cache port=%d header timeout=%s", cfg.Cache.Port, cfg.Server.ReadHeaderTimeout)
	}
}

func TestSessionLifetimeOverrides(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KNOWLEDGE_CORE_IDENTITY_SESSION_MAX_TTL", "168h")
	t.Setenv("KNOWLEDGE_CORE_IDENTITY_SESSION_IDLE_TTL", "")
	cmd, opts := newCommand()
	cfg, _, err := opts.Load(cmd)
	if err != nil || cfg.Identity.SessionIdleTTL != 168*time.Hour || cfg.Identity.SessionMaxTTL != 168*time.Hour {
		t.Fatalf("maximum-only override: idle=%s max=%s err=%v", cfg.Identity.SessionIdleTTL, cfg.Identity.SessionMaxTTL, err)
	}
	setFlag(t, cmd, "identity-session-idle-ttl", "30m")
	cfg, _, err = opts.Load(cmd)
	if err != nil || cfg.Identity.SessionIdleTTL != 30*time.Minute {
		t.Fatalf("explicit idle timeout: idle=%s err=%v", cfg.Identity.SessionIdleTTL, err)
	}
	setFlag(t, cmd, "identity-session-idle-ttl", "720h")
	if _, _, err := opts.Load(cmd); err == nil {
		t.Fatal("accepted explicit idle timeout above maximum lifetime")
	}
}

// TestLoadUsesFreshViperStateForEachInvocation rejects cross-command config leakage.
// TestLoadUsesFreshViperStateForEachInvocation 验证每次加载都使用独立 Viper 状态。
func TestLoadUsesFreshViperStateForEachInvocation(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "")
	firstPath := filepath.Join(t.TempDir(), "first.yaml")
	secondPath := filepath.Join(t.TempDir(), "second.yaml")
	for path, port := range map[string]string{firstPath: "8181", secondPath: "8282"} {
		if err := os.WriteFile(path, []byte("server:\n  port: "+port+"\n"), 0o600); err != nil {
			t.Fatalf("write config %s: %v", path, err)
		}
	}
	for path, want := range map[string]int{firstPath: 8181, secondPath: 8282} {
		cmd, opts := newCommand()
		setFlag(t, cmd, "config", path)
		cfg, _, err := opts.Load(cmd)
		if err != nil {
			t.Fatalf("load %s: %v", path, err)
		}
		if cfg.Server.Port != want {
			t.Errorf("config %s server port = %d, want %d", path, cfg.Server.Port, want)
		}
	}
}

// TestLoadRejectsExplicitEmptyConfigPath keeps an explicitly empty path from selecting defaults.
// TestLoadRejectsExplicitEmptyConfigPath 确保显式空路径不会回退到默认配置文件。
func TestLoadRejectsExplicitEmptyConfigPath(t *testing.T) {
	cmd, opts := newCommand()
	setFlag(t, cmd, "config", "")
	if _, _, err := opts.Load(cmd); err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("error = %v, want explicit empty path error", err)
	}
}

// TestLoadEnabledIdentityReadsNotificationSecretsFromEnvironment verifies email secrets stay out of command-line flags.
// TestLoadEnabledIdentityReadsNotificationSecretsFromEnvironment 验证邮件秘密通过环境变量加载且不会暴露为命令行参数。
func TestLoadEnabledIdentityReadsNotificationSecretsFromEnvironment(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_IDENTITY_ENABLED", "true")
	t.Setenv("KNOWLEDGE_CORE_IDENTITY_COOKIE_SECURE", "true")
	t.Setenv("KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL", "https://app.example.com")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_PAYLOAD_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_SMTP_HOST", "smtp.example.com")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_SMTP_PORT", "587")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_SMTP_USERNAME", "test-mailer")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_SMTP_PASSWORD", "test-mailer-password")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_SMTP_FROM", "noreply@example.com")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_WORKER_COUNT", "6")
	t.Setenv("KNOWLEDGE_CORE_NOTIFICATION_POLL_INTERVAL", "2s")

	cmd, opts := newCommand()
	cfg, _, err := opts.Load(cmd)
	if err != nil {
		t.Fatalf("load identity configuration: %v", err)
	}
	if !cfg.Identity.Enabled || cfg.Notification.PayloadEncryptionKey == "" || cfg.Notification.SMTPHost != "smtp.example.com" || cfg.Notification.SMTPUsername != "test-mailer" || cfg.Notification.WorkerCount != 6 || cfg.Notification.PollInterval.String() != "2s" {
		t.Errorf("identity or notification config was not loaded from environment: identity=%+v notification=%+v", cfg.Identity, cfg.Notification)
	}
	for _, flag := range []string{"identity-github-client-secret", "notification-payload-encryption-key", "notification-smtp-password"} {
		if cmd.Flags().Lookup(flag) != nil {
			t.Errorf("secret flag %q must not be registered", flag)
		}
	}
}

// TestDefaultOptionsRegisterDomainFlags verifies legacy and newly added flag names.
// TestDefaultOptionsRegisterDomainFlags 验证原有标志名与新增域标志均已注册。
func TestDefaultOptionsRegisterDomainFlags(t *testing.T) {
	cmd, _ := newCommand()
	for _, name := range []string{"config", "http-address", "http-port", "postgres-host", "postgres-port", "redis-host", "redis-port", "log-level", "swagger-enabled", "http-request-timeout", "http-read-timeout", "postgres-password", "redis-pool-size", "identity-enabled", "notification-smtp-port", "notification-smtp-allow-unauthenticated", "notification-worker-count", "notification-poll-interval", "notification-send-timeout", "observability-enabled", "observability-otlp-endpoint", "observability-sample-ratio"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("flag %q was not registered", name)
		}
	}
}

func newCommand() (*cobra.Command, *Options) {
	cmd := &cobra.Command{Use: "test"}
	opts := NewOptions()
	opts.AddFlags(cmd)
	return cmd, opts
}

func setFlag(t *testing.T, cmd *cobra.Command, name, value string) {
	t.Helper()
	if err := cmd.Flags().Set(name, value); err != nil {
		t.Fatalf("set %s: %v", name, err)
	}
}

func TestRequestTimeoutSources(t *testing.T) {
	t.Setenv("KNOWLEDGE_CORE_SERVER_REQUEST_TIMEOUT", "9s")
	cmd, opts := newCommand()
	cfg, _, err := opts.Load(cmd)
	if err != nil || cfg.Server.RequestTimeout.String() != "9s" {
		t.Fatal("request timeout environment binding", err)
	}
	setFlag(t, cmd, "http-request-timeout", "7s")
	cfg, _, err = opts.Load(cmd)
	if err != nil || cfg.Server.RequestTimeout.String() != "7s" {
		t.Fatal("request timeout flag precedence", err)
	}
}
