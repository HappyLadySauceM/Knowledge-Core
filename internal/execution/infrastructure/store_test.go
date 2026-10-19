package infrastructure

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
)

// TestOperationsAndArtifactsTruncateInsteadOfFailing keeps the queue usable when leftover
// rows exceed the retention limit: both reads truncate instead of rejecting the run.
// TestOperationsAndArtifactsTruncateInsteadOfFailing 保证遗留行超过保留上限时队列仍可用：
// 两个读取都截断返回，而不是拒绝该运行。
func TestOperationsAndArtifactsTruncateInsteadOfFailing(t *testing.T) {
	ctx := context.Background()
	db, pool, e := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "truncation.db")})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { _ = pool.Close() }()
	if e = sqlitemigrations.Apply(ctx, pool); e != nil {
		t.Fatal(e)
	}
	store := NewStore(db)
	task := taskRow{ID: "task-1", OrganizationID: "org-1", InitiatorID: "human-1", Title: "t", Data: "{}", CreatedAt: time.Now().UTC()}
	if e = db.Create(&task).Error; e != nil {
		t.Fatal(e)
	}
	run := runRow{ID: "run-1", OrganizationID: "org-1", TaskID: task.ID, Status: "running", Number: 1, Fence: 1, LeaseUntil: time.Now().UTC(), CreatedAt: time.Now().UTC(), Data: "{}", Snapshot: "{}"}
	if e = db.Create(&run).Error; e != nil {
		t.Fatal(e)
	}
	now := time.Now().UTC()
	for i := 0; i < 25; i++ {
		if e = db.Create(&operationRow{RunID: run.ID, ID: fmt.Sprintf("op-%02d", i), Data: fmt.Sprintf(`{"id":"op-%02d"}`, i), CreatedAt: now.Add(time.Duration(i) * time.Second)}).Error; e != nil {
			t.Fatal(e)
		}
		if e = db.Create(&artifactRow{RunID: run.ID, ID: fmt.Sprintf("art-%02d", i), Data: fmt.Sprintf(`{"id":"art-%02d"}`, i), CreatedAt: now.Add(time.Duration(i) * time.Second)}).Error; e != nil {
			t.Fatal(e)
		}
	}
	operations, e := store.Operations(ctx, run.ID)
	if e != nil {
		t.Fatal("operations beyond the limit failed the read", e)
	}
	if len(operations) != 20 || operations[0].ID != "op-00" || operations[19].ID != "op-19" {
		t.Fatal("operations were not deterministically truncated", len(operations))
	}
	artifacts, e := store.Artifacts(ctx, run.ID)
	if e != nil {
		t.Fatal("artifacts beyond the limit failed the read", e)
	}
	if len(artifacts) != 20 || artifacts[0].ID != "art-00" || artifacts[19].ID != "art-19" {
		t.Fatal("artifacts were not deterministically truncated", len(artifacts))
	}
}
