// Package main provides a checksum-verified, advisory-locked PostgreSQL migration CLI.
// Package main 提供校验迁移和 advisory lock 保护的 PostgreSQL 迁移命令。
package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
)

const migrationLockID int64 = 6431702489026314811

var migrationFilePattern = regexp.MustCompile(`^[0-9]{3,}_[a-z0-9][a-z0-9_-]*\.sql$`)
var schemaNamePattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

type migrationFile struct {
	version  string
	number   uint64
	sql      string
	checksum string
}

// main loads PostgreSQL settings and exits nonzero for every failed migration.
// main 加载 PostgreSQL 配置，并在迁移失败时返回非零退出码。
func main() {
	if err := runCLI(); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

// runCLI validates flags and delegates one bounded run to the migration engine.
// runCLI 校验命令行参数并将本次有时限的运行交给迁移引擎。
func runCLI() error {
	configPath := flag.String("config", "", "Path to a YAML configuration file")
	migrationsDir := flag.String("dir", "sql/migrations", "Root directory containing numbered SQL migrations")
	flag.Parse()
	if strings.TrimSpace(*migrationsDir) == "" {
		return errors.New("migration directory cannot be empty")
	}
	cfg, err := loadDatabaseConfig(*configPath)
	if err != nil {
		return err
	}
	// The migration CLI never changes severity; the level variable is discarded.
	// 迁移 CLI 不会改变日志级别，因此忽略级别变量。
	log, _, err := logging.New("info", os.Stderr)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	return runMigrations(ctx, cfg, *migrationsDir, log)
}

// runMigrations holds one session lock and one transaction per migration file.
// runMigrations 持有一个会话锁，并对每份迁移文件使用独立事务。
func runMigrations(ctx context.Context, cfg config.DatabaseConfig, migrationsDir string, log *slog.Logger) (retErr error) {
	return runMigrationsInSchema(ctx, cfg, migrationsDir, log, "public")
}

// runMigrationsInSchema isolates migration bookkeeping within one validated PostgreSQL schema.
// runMigrationsInSchema 在经过校验的 PostgreSQL schema 中隔离迁移记录。
func runMigrationsInSchema(ctx context.Context, cfg config.DatabaseConfig, migrationsDir string, log *slog.Logger, schema string) (retErr error) {
	if ctx == nil || log == nil {
		return errors.New("migration context and logger are required")
	}
	if !schemaNamePattern.MatchString(schema) {
		return errors.New("migration schema must be a plain SQL identifier")
	}
	if err := cfg.Validate(); err != nil {
		return fmt.Errorf("validate database configuration: %w", err)
	}
	files, err := loadMigrations(migrationsDir)
	if err != nil {
		return err
	}
	dsn := database.PostgreSQLDSN(cfg)
	connCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("parse PostgreSQL connection configuration")
	}
	connCfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	if connCfg.RuntimeParams == nil {
		connCfg.RuntimeParams = make(map[string]string)
	}
	connCfg.RuntimeParams["search_path"] = schema
	conn, err := pgx.ConnectConfig(ctx, connCfg)
	if err != nil {
		return fmt.Errorf("connect to PostgreSQL for migrations: %w", err)
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := conn.Close(closeCtx); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("release PostgreSQL migration connection: %w", err))
		}
	}()
	if err := conn.Ping(ctx); err != nil {
		return fmt.Errorf("connect to PostgreSQL for migrations: %w", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrationLockID); err != nil {
		return fmt.Errorf("acquire migration lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock($1)`, migrationLockID); err != nil {
			retErr = errors.Join(retErr, fmt.Errorf("release migration lock: %w", err))
		}
	}()
	if _, err := conn.Exec(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    checksum CHAR(64) NOT NULL,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
)`); err != nil {
		return fmt.Errorf("create migration tracking table: %w", err)
	}
	for _, file := range files {
		var existingChecksum string
		err := conn.QueryRow(ctx, `SELECT checksum FROM schema_migrations WHERE version = $1`, file.version).Scan(&existingChecksum)
		switch {
		case err == nil && existingChecksum != file.checksum:
			return fmt.Errorf("migration %s has changed after being applied; restore the original SQL or create a new version", file.version)
		case err == nil:
			log.InfoContext(ctx, "SQL migration already applied", "version", file.version)
			continue
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("read migration record %s: %w", file.version, err)
		}

		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin transaction for migration %s: %w", file.version, err)
		}
		if _, err := tx.Exec(ctx, file.sql); err != nil {
			rollbackErr := tx.Rollback(ctx)
			return errors.Join(fmt.Errorf("execute migration %s: %w", file.version, err), rollbackErr)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)`, file.version, file.checksum); err != nil {
			rollbackErr := tx.Rollback(ctx)
			return errors.Join(fmt.Errorf("record migration %s: %w", file.version, err), rollbackErr)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit migration %s: %w", file.version, err)
		}
		log.InfoContext(ctx, "SQL migration applied", "version", file.version)
	}
	log.InfoContext(ctx, "SQL migrations completed", "count", len(files))
	return nil
}

// loadMigrations validates, hashes, and numerically sorts every recursive SQL migration.
// loadMigrations 校验、计算校验和，并按数字版本排序所有递归扫描到的 SQL 迁移。
func loadMigrations(root string) ([]migrationFile, error) {
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("migration directory cannot be empty")
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("inspect migration directory: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("migration path must be a directory")
	}
	files := make([]migrationFile, 0)
	versions := make(map[uint64]string)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("walk migration directory: %w", walkErr)
		}
		if entry.IsDir() || entry.Type()&fs.ModeSymlink != 0 || strings.ToLower(filepath.Ext(entry.Name())) != ".sql" {
			return nil
		}
		if !migrationFilePattern.MatchString(entry.Name()) {
			return fmt.Errorf("invalid migration filename %q: expected NNN_name.sql", entry.Name())
		}
		prefix, _, _ := strings.Cut(entry.Name(), "_")
		number, err := strconv.ParseUint(prefix, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid numeric migration version in %q: %w", entry.Name(), err)
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("resolve migration path: %w", err)
		}
		version := strings.TrimSuffix(filepath.ToSlash(relative), ".sql")
		if existing, duplicate := versions[number]; duplicate {
			return fmt.Errorf("duplicate migration number %d in %s and %s", number, existing, version)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", version, err)
		}
		if strings.TrimSpace(string(body)) == "" {
			return fmt.Errorf("migration %s is empty", version)
		}
		checksum := sha256.Sum256(body)
		versions[number] = version
		files = append(files, migrationFile{version: version, number: number, sql: string(body), checksum: fmt.Sprintf("%x", checksum)})
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(files, func(i, j int) bool {
		if files[i].number == files[j].number {
			return files[i].version < files[j].version
		}
		return files[i].number < files[j].number
	})
	return files, nil
}
