package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// TestMigrationEngineWithDisposableSchema verifies atomicity, locking, checksum checks, and idempotency.
// TestMigrationEngineWithDisposableSchema 验证事务回滚、互斥锁、校验和与重复运行。
func TestMigrationEngineWithDisposableSchema(t *testing.T) {
	dsn := os.Getenv("KNOWLEDGE_CORE_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set KNOWLEDGE_CORE_MIGRATION_TEST_DSN to a dedicated disposable PostgreSQL database")
	}
	cfg, err := migrationTestConfig(dsn)
	if err != nil {
		t.Fatal("migration integration DSN is invalid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to designated migration test database: %v", err)
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create isolated test schema name: %v", err)
	}
	schema := "kc_migration_test_" + hex.EncodeToString(random[:])
	quotedSchema := (pgx.Identifier{schema}).Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create isolated migration test schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop isolated migration test schema: %v", err)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close migration integration connection: %v", err)
		}
	})
	if _, err := admin.Exec(ctx, "SET search_path TO "+quotedSchema); err != nil {
		t.Fatalf("select isolated migration test schema: %v", err)
	}
	if err := runMigrationsInSchema(ctx, cfg, filepath.Join("..", "migrations"), slog.New(slog.NewJSONHandler(io.Discard, nil)), schema); err != nil {
		t.Fatalf("apply repository SQL migrations: %v", err)
	}
	var notificationIndexes int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE schemaname = $1 AND indexname IN ('email_outbox_ready_idx', 'email_outbox_expiry_idx', 'email_outbox_sending_lease_idx', 'email_outbox_failed_idx')`, schema).Scan(&notificationIndexes); err != nil || notificationIndexes != 4 {
		t.Fatalf("notification outbox index count = %d, error = %v; want 4", notificationIndexes, err)
	}
	var outboxExists bool
	if err := admin.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, schema+`.email_outbox`).Scan(&outboxExists); err != nil || !outboxExists {
		t.Fatalf("notification migration did not create its outbox table: exists=%v error=%v", outboxExists, err)
	}
	root := t.TempDir()
	writeMigration(t, root, "001_probe.sql", "CREATE TABLE migration_probe (id integer PRIMARY KEY); INSERT INTO migration_probe (id) VALUES (1), (2);")
	log := slog.New(slog.NewJSONHandler(io.Discard, nil))
	if err := runMigrationsInSchema(ctx, cfg, root, log, schema); err != nil {
		t.Fatalf("apply multi-statement migration: %v", err)
	}
	var count int
	if err := admin.QueryRow(ctx, "SELECT count(*) FROM migration_probe").Scan(&count); err != nil || count != 2 {
		t.Fatalf("multi-statement transaction produced %d rows: %v", count, err)
	}

	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			results <- runMigrationsInSchema(ctx, cfg, root, log, schema)
		}()
	}
	close(start)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent migration run: %v", err)
		}
	}

	writeMigration(t, root, "002_rollback.sql", "CREATE TABLE should_rollback (id integer); SELECT knowledge_core_missing_test_function();")
	if err := runMigrationsInSchema(ctx, cfg, root, log, schema); err == nil {
		t.Fatal("expected the invalid migration statement to fail")
	}
	var rolledBack sql.NullString
	if err := admin.QueryRow(ctx, "SELECT to_regclass('should_rollback')::text").Scan(&rolledBack); err != nil || rolledBack.Valid {
		t.Fatalf("failed migration left partial DDL behind: relation=%v err=%v", rolledBack, err)
	}

	writeMigration(t, root, "001_probe.sql", "CREATE TABLE migration_probe (id integer PRIMARY KEY); INSERT INTO migration_probe (id) VALUES (1);")
	if err := runMigrationsInSchema(ctx, cfg, root, log, schema); err == nil || !strings.Contains(err.Error(), "has changed") {
		t.Fatalf("edited applied migration was not rejected: %v", err)
	}
}

// migrationTestConfig maps one explicitly supplied disposable PostgreSQL URL to validated test settings.
// migrationTestConfig 将显式提供的一次性 PostgreSQL URL 转换为已校验的测试配置。
func migrationTestConfig(dsn string) (config.DatabaseConfig, error) {
	u, err := url.Parse(dsn)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.User == nil || u.Hostname() == "" || u.Path == "" {
		return config.DatabaseConfig{}, errors.New("a PostgreSQL URL with user, host, database, and port is required")
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 {
		return config.DatabaseConfig{}, errors.New("test database port is invalid")
	}
	cfg := config.DatabaseConfig(options.NewPostgreSQLOptions())
	cfg.Host = u.Hostname()
	cfg.Port = port
	cfg.User = u.User.Username()
	cfg.Password, _ = u.User.Password()
	cfg.Name = strings.TrimPrefix(u.Path, "/")
	cfg.SSLMode = u.Query().Get("sslmode")
	if cfg.SSLMode == "" {
		cfg.SSLMode = "disable"
	}
	if err := cfg.Validate(); err != nil {
		return config.DatabaseConfig{}, fmt.Errorf("validate test settings: %w", err)
	}
	return cfg, nil
}
