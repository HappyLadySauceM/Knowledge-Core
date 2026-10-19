package database

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestSQLiteMaintenanceChild(t *testing.T) {
	path := os.Getenv("KC_MAINTENANCE_CHILD_PATH")
	if path == "" {
		return
	}
	lease, err := AcquireSQLiteMaintenance(path, os.Getenv("KC_MAINTENANCE_CHILD_MODE") == "exclusive")
	if os.Getenv("KC_MAINTENANCE_CHILD_BUSY") == "true" {
		if !errors.Is(err, ErrSQLiteMaintenanceBusy) {
			t.Fatalf("expected process-level exclusion, got %v", err)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if err = lease.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteMaintenanceSharesServiceLifetimeAndExcludesBackupAcrossProcesses(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "knowledge.db")
	child := func(mode string, busy bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		command := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestSQLiteMaintenanceChild$")
		expected := "false"
		if busy {
			expected = "true"
		}
		command.Env = append(os.Environ(), "KC_MAINTENANCE_CHILD_PATH="+path, "KC_MAINTENANCE_CHILD_MODE="+mode, "KC_MAINTENANCE_CHILD_BUSY="+expected)
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("child maintenance lock: %v: %s", err, out)
		}
	}
	service, err := AcquireSQLiteMaintenance(path, false)
	if err != nil {
		t.Fatal(err)
	}
	child("shared", false)
	child("exclusive", true)
	if err = service.Close(); err != nil {
		t.Fatal(err)
	}
	backup, err := AcquireSQLiteMaintenance(path, true)
	if err != nil {
		t.Fatal(err)
	}
	child("shared", true)
	child("exclusive", true)
	if err = backup.Close(); err != nil {
		t.Fatal(err)
	}
	child("exclusive", false)
	if _, err = os.Stat(path + ".maintenance.lock"); err != nil {
		t.Fatal("lock inode must survive release", err)
	}
}
