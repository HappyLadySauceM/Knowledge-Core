package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLoadDatabaseConfigIgnoresUnrelatedDomains keeps migrations independent of API and Redis settings.
// TestLoadDatabaseConfigIgnoresUnrelatedDomains 确保迁移不依赖 API 与 Redis 配置。
func TestLoadDatabaseConfigIgnoresUnrelatedDomains(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	body := "server:\n  port: invalid-port\n  read-timeout: invalid-duration\ncache:\n  port: [invalid]\nlogging:\n  level: invalid\ndatabase:\n  port: 5444\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := loadDatabaseConfig(path)
	if err != nil {
		t.Fatalf("load database config: %v", err)
	}
	if cfg.Port != 5444 || cfg.Host != "127.0.0.1" {
		t.Fatalf("database settings = %+v, want YAML port and PostgreSQL defaults", cfg)
	}
}

// TestLoadDatabaseConfigUsesEnvironmentAndPostgreSQLValidation checks domain env precedence and errors.
// TestLoadDatabaseConfigUsesEnvironmentAndPostgreSQLValidation 验证数据库环境变量优先级和校验。
func TestLoadDatabaseConfigUsesEnvironmentAndPostgreSQLValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("database:\n  password: yaml-secret\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	t.Setenv("KNOWLEDGE_CORE_DATABASE_PASSWORD", "environment-secret")
	cfg, err := loadDatabaseConfig(path)
	if err != nil {
		t.Fatalf("load database config: %v", err)
	}
	if cfg.Password != "environment-secret" {
		t.Fatalf("database password = %q, want environment value", cfg.Password)
	}

	if err := os.WriteFile(path, []byte("database:\n  port: 0\n"), 0o600); err != nil {
		t.Fatalf("write invalid config: %v", err)
	}
	if _, err := loadDatabaseConfig(path); err == nil || !strings.Contains(err.Error(), "database.port") {
		t.Fatalf("error = %v, want a database.port validation error", err)
	}
}

// TestLoadDatabaseConfigAllowsMissingDefaultFile supports environment-only migration runs.
// TestLoadDatabaseConfigAllowsMissingDefaultFile 支持仅通过环境变量运行迁移。
func TestLoadDatabaseConfigAllowsMissingDefaultFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := loadDatabaseConfig(""); err != nil {
		t.Fatalf("load default PostgreSQL settings: %v", err)
	}
}

// TestLoadDatabaseConfigRejectsExplicitMissingFile reports an invalid operator-supplied path.
// TestLoadDatabaseConfigRejectsExplicitMissingFile 报告运维人员显式指定的无效路径。
func TestLoadDatabaseConfigRejectsExplicitMissingFile(t *testing.T) {
	_, err := loadDatabaseConfig(filepath.Join(t.TempDir(), "missing.yaml"))
	if err == nil || !strings.Contains(err.Error(), "configuration file") {
		t.Fatalf("error = %v, want a configuration file error", err)
	}
}
