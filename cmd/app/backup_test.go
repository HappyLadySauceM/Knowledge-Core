package app

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	migrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
)

func TestBackupCommandDoesNotRequireCache(t *testing.T) {
	source := filepath.Join(t.TempDir(), "source.db")
	_, pool, err := database.Open(context.Background(), config.DatabaseConfig{Driver: "sqlite", Path: source})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrations.Apply(context.Background(), pool); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "snapshot.db")
	command := newBackupCommand()
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"--sql-only", "--sqlite-path", source, "--destination", destination, "--cache-driver", "redis", "--redis-port", "1"})
	if err := command.Execute(); err != nil {
		t.Fatal("database backup depended on unreachable cache", err)
	}
	if info, err := os.Stat(destination); err != nil || info.Size() == 0 {
		t.Fatal("snapshot missing", err)
	}
}

func TestBackupCommandRejectsMissingSource(t *testing.T) {
	source := filepath.Join(t.TempDir(), "missing.db")
	destination := filepath.Join(t.TempDir(), "snapshot.db")
	command := newBackupCommand()
	command.SetOut(io.Discard)
	command.SetErr(io.Discard)
	command.SetArgs([]string{"--sqlite-path", source, "--destination", destination})
	if err := command.Execute(); err == nil {
		t.Fatal("missing source backed up")
	}
	for _, path := range []string{source, destination} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("failed backup created storage", path, err)
		}
	}
}
