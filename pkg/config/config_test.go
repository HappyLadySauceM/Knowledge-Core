package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadUsesEnvironmentBeforeYAMLAndPreservesDefaults verifies configuration precedence.
// TestLoadUsesEnvironmentBeforeYAMLAndPreservesDefaults 验证配置来源优先级。
func TestLoadUsesEnvironmentBeforeYAMLAndPreservesDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  port: 8181\ndatabase:\n  password: yaml-secret\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "8282")
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "environment-secret")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Server.Port != 8282 || cfg.Database.Password != "environment-secret" {
		t.Fatalf("environment values did not override YAML: HTTP=%d", cfg.Server.Port)
	}
	if cfg.Cache.Port != 6380 || cfg.Server.ReadHeaderTimeout.String() != "5s" {
		t.Fatalf("unmodified fields lost defaults: cache=%d headerTimeout=%s", cfg.Cache.Port, cfg.Server.ReadHeaderTimeout)
	}
}

// TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig verifies first-run operation without a secret file.
// TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig 验证没有本地密钥文件时可从环境变量启动。
func TestLoadMissingDefaultAcceptsEnvironmentOnlyConfig(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("KNOWLEDGE_CORE_SERVER_PORT", "")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("load default configuration: %v", err)
	}
	if cfg.Server.Port != 8081 {
		t.Fatalf("default HTTP port = %d, want 8081", cfg.Server.Port)
	}
}

// TestLoadExplicitMissingFileFails makes a mistyped deployment path visible at startup.
// TestLoadExplicitMissingFileFails 确保部署时显式指定的错误路径会在启动时报告。
func TestLoadExplicitMissingFileFails(t *testing.T) {
	_, err := Load(filepath.Join(t.TempDir(), "absent.yaml"))
	if err == nil || !strings.Contains(err.Error(), "configuration file") {
		t.Fatalf("error = %v, want a configuration file error", err)
	}
}

// TestLoadRejectsInvalidParsedConfig rejects unsafe YAML after environment merging.
// TestLoadRejectsInvalidParsedConfig 在合并环境变量后拒绝不安全的 YAML 配置。
func TestLoadRejectsInvalidParsedConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  port: 0\n"), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	_, err := Load(path)
	if err == nil || !strings.Contains(err.Error(), "server.port") {
		t.Fatalf("error = %v, want a server.port validation error", err)
	}
}

// TestLoadForDatabaseIgnoresUnrelatedAPIAndCacheValidation lets migrations run without those services.
// TestLoadForDatabaseIgnoresUnrelatedAPIAndCacheValidation 验证迁移不依赖 API 与 Redis 参数。
func TestLoadForDatabaseIgnoresUnrelatedAPIAndCacheValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("server:\n  port: 0\ncache:\n  port: 0\nlogging:\n  level: invalid\n"), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	cfg, err := LoadForDatabase(path)
	if err != nil {
		t.Fatalf("load database config independently: %v", err)
	}
	if err := cfg.Database.Validate(); err != nil {
		t.Fatalf("database settings were not retained: %v", err)
	}
}

// TestLoadForDatabaseRejectsInvalidDatabaseSettings ensures management commands still validate their connection.
// TestLoadForDatabaseRejectsInvalidDatabaseSettings 确保数据库管理命令仍会校验连接配置。
func TestLoadForDatabaseRejectsInvalidDatabaseSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("database:\n  port: 0\n"), 0o600); err != nil {
		t.Fatalf("write test config: %v", err)
	}
	_, err := LoadForDatabase(path)
	if err == nil || !strings.Contains(err.Error(), "database.port") {
		t.Fatalf("error = %v, want a database.port validation error", err)
	}
}
