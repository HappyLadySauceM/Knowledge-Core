package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

func TestSQLiteOpenPreservesLiteralPathAndPragmas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "百分比%23 # space.db")
	db, pool, err := Open(context.Background(), config.DatabaseConfig{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}
	var actual string
	if err := db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&actual).Error; err != nil || filepath.Clean(actual) != path {
		t.Fatalf("opened another file: %q, %v", actual, err)
	}
	var mode string
	if err := pool.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatal(mode, err)
	}
	for pragma, expected := range map[string]int{"foreign_keys": 1, "busy_timeout": 5000} {
		var value int
		if err := pool.QueryRow("PRAGMA " + pragma).Scan(&value); err != nil || value != expected {
			t.Fatal(pragma, value, err)
		}
	}
	if pool.Stats().MaxOpenConnections != 1 {
		t.Fatal("unbounded SQLite pool")
	}
}

func TestPostgreSQLOpenConfiguredPool(t *testing.T) {
	dsn := os.Getenv("KNOWLEDGE_CORE_MIGRATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set KNOWLEDGE_CORE_MIGRATION_TEST_DSN to a disposable database")
	}
	u, err := url.Parse(dsn)
	if err != nil || u.User == nil {
		t.Fatal("invalid test DSN")
	}
	cfg := config.DatabaseConfig(options.NewPostgreSQLOptions())
	cfg.Driver = "postgres"
	cfg.Host, cfg.Name, cfg.User = u.Hostname(), strings.TrimPrefix(u.Path, "/"), u.User.Username()
	cfg.Port, err = strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal("invalid test port")
	}
	cfg.Password, _ = u.User.Password()
	cfg.SSLMode = u.Query().Get("sslmode")
	cfg.MaxOpenConns, cfg.MaxIdleConns = 4, 2
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	db, pool, err := Open(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.PingContext(ctx); err != nil {
		t.Fatal(err)
	}
	if db.Dialector.Name() != "postgres" || pool.Stats().MaxOpenConnections != 4 {
		t.Fatal("configured pool was not used")
	}
}

func TestCanceledOpenCreatesNoStorage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "absent", "core.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	db, pool, err := Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: path})
	if !errors.Is(err, context.Canceled) || db != nil || pool != nil {
		t.Fatal("canceled open acquired resources", err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("canceled open created storage", err)
	}
}

type failingSQLiteTransaction struct{ commitErr, rollbackErr error }

func (t failingSQLiteTransaction) Commit() error   { return t.commitErr }
func (t failingSQLiteTransaction) Rollback() error { return t.rollbackErr }

func TestFailedSQLiteRollbackInvalidatesConnection(t *testing.T) {
	commitErr, rollbackErr := errors.New("commit failure"), errors.New("rollback failure")
	connection := &sqliteConnection{}
	tx := &sqliteTransaction{Tx: failingSQLiteTransaction{commitErr, rollbackErr}, connection: connection}
	err := tx.Commit()
	if !errors.Is(err, commitErr) || !errors.Is(err, rollbackErr) || connection.IsValid() {
		t.Fatal("uncertain connection remained reusable or errors were lost", err)
	}
}
