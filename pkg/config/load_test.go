package config

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// TestLoadMergesYAMLEnvironmentAndDefaults verifies source precedence and typed defaults.
// TestLoadMergesYAMLEnvironmentAndDefaults 验证配置来源优先级与类型化默认值。
func TestLoadMergesYAMLEnvironmentAndDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  port: 8181\n  read-timeout: 12s\ndatabase:\n  password: yaml-secret\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8282")
	t.Setenv("KNOWLEDGE_CORE_SERVER_TRUSTED_PROXIES", "10.0.0.0/8")
	t.Setenv("KNOWLEDGE_CORE_SERVER_READ_TIMEOUT", "17s")
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "environment-secret")

	cfg, err := Load(configuredViper(t), path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Server.Port != 8282 || cfg.Database.Password != "environment-secret" {
		t.Fatalf("environment values did not override YAML: HTTP=%d", cfg.Server.Port)
	}
	if cfg.Cache.Port != 6380 || cfg.Server.ReadHeaderTimeout.String() != "5s" {
		t.Fatalf("unmodified fields lost defaults: cache=%d headerTimeout=%s", cfg.Cache.Port, cfg.Server.ReadHeaderTimeout)
	}
	if cfg.Server.ReadTimeout.String() != "17s" {
		t.Fatalf("read timeout = %s, want environment duration 17s", cfg.Server.ReadTimeout)
	}
	if len(cfg.Server.TrustedProxies) != 1 || cfg.Server.TrustedProxies[0] != "10.0.0.0/8" {
		t.Fatalf("trusted proxies = %v, want the environment CIDR", cfg.Server.TrustedProxies)
	}
}

// TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig covers first-run startup without a local file.
// TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig 覆盖没有本地文件时仅用默认值和环境变量启动。
func TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "")
	cfg, err := Load(configuredViper(t), "")
	if err != nil {
		t.Fatalf("load default configuration: %v", err)
	}
	if cfg.Server.Port != 8081 {
		t.Fatalf("default HTTP port = %d, want 8081", cfg.Server.Port)
	}
}

// TestLoadExplicitMissingFileFails keeps deployment path mistakes visible at startup.
// TestLoadExplicitMissingFileFails 确保部署时显式指定的错误路径会在启动时报告。
func TestLoadExplicitMissingFileFails(t *testing.T) {
	_, err := Load(configuredViper(t), filepath.Join(t.TempDir(), "absent.yaml"))
	if err == nil || !strings.Contains(err.Error(), "configuration file") {
		t.Fatalf("error = %v, want a configuration file error", err)
	}
}

// TestLoadRejectsInvalidDecodedValues validates settings after all sources are merged.
// TestLoadRejectsInvalidDecodedValues 验证合并所有配置来源后会拒绝非法值。
func TestLoadRejectsInvalidDecodedValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  port: 0\n"), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	_, err := Load(configuredViper(t), path)
	if err == nil || !strings.Contains(err.Error(), "server.port") {
		t.Fatalf("error = %v, want a server.port validation error", err)
	}
}

// TestLoadRejectsNilViper ensures source isolation is an explicit caller responsibility.
// TestLoadRejectsNilViper 确保调用方必须显式提供独立的配置实例。
func TestLoadRejectsNilViper(t *testing.T) {
	if _, err := Load(nil, ""); err == nil {
		t.Fatal("Load(nil) succeeded, want an error")
	}
}

func TestAgentEnvironmentConfigIsStartupOnlyAndSecretFree(t *testing.T) {
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	t.Setenv("KNOWLEDGE_CORE_AGENT_MASTER_KEY", key)
	t.Setenv("KNOWLEDGE_CORE_AGENT_ALLOWED_ENDPOINTS", "http://127.0.0.1:11434/v1,https://private.example/v1")
	cfg, e := Load(configuredViper(t), "")
	if e != nil {
		t.Fatal(e)
	}
	if cfg.Agent.MasterKey != key || len(cfg.Agent.AllowedEndpoints) != 2 {
		t.Fatal("agent environment bindings missing")
	}
	body, e := json.Marshal(cfg.Agent)
	if e != nil || strings.Contains(string(body), key) {
		t.Fatal("master key exposed")
	}
	t.Setenv("KNOWLEDGE_CORE_AGENT_MASTER_KEY", "invalid-master-secret")
	if _, e = Load(configuredViper(t), ""); e == nil || strings.Contains(e.Error(), "invalid-master-secret") {
		t.Fatal("invalid master key not safely rejected")
	}
}

func configuredViper(t *testing.T) *viper.Viper {
	t.Helper()
	v := viper.New()
	server := options.NewServerOptions()
	database := options.NewPostgreSQLOptions()
	cache := options.NewRedisOptions()
	logging := options.NewLoggingOptions()
	swagger := options.NewSwaggerOptions()
	media := options.NewMediaOptions()
	agent := options.NewAgentOptions()
	for _, bind := range []func(*viper.Viper) error{
		server.BindViper,
		database.BindViper,
		cache.BindViper,
		logging.BindViper,
		swagger.BindViper,
		media.BindViper,
		agent.BindViper,
	} {
		if err := bind(v); err != nil {
			t.Fatalf("bind default config: %v", err)
		}
	}
	return v
}
