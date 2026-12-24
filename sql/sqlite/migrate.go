// Package sqlite applies embedded, checksum-protected SQLite migrations.
// Package sqlite 执行内嵌且具有校验和保护的 SQLite 迁移。
package sqlite

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"sort"
)

//go:embed *.sql
var migrations embed.FS

// Apply migrates within one immediate transaction and rejects changed applied SQL.
// Apply 在一个立即写事务中迁移，并拒绝已应用 SQL 发生变更。
func Apply(ctx context.Context, db *sql.DB) (result error) {
	// Rebuilding users must not cascade deletes into dependent tables. Check all references before commit.
	// 重建用户表时避免级联删除关联数据，提交前检查全部外键。
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err = conn.ExecContext(ctx, "PRAGMA foreign_keys=OFF"); err != nil {
		return err
	}
	defer func() {
		_, restoreErr := conn.ExecContext(context.Background(), "PRAGMA foreign_keys=ON")
		result = errors.Join(result, restoreErr)
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY,checksum text NOT NULL)"); err != nil {
		return err
	}
	entries, err := migrations.ReadDir(".")
	if err != nil {
		return err
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, e := range entries {
		body, err := migrations.ReadFile(e.Name())
		if err != nil {
			return err
		}
		body = bytes.ReplaceAll(body, []byte("\r\n"), []byte("\n"))
		sum := fmt.Sprintf("%x", sha256.Sum256(body))
		var previous string
		err = tx.QueryRowContext(ctx, "SELECT checksum FROM schema_migrations WHERE name=?", e.Name()).Scan(&previous)
		if err == nil {
			if previous != sum {
				return fmt.Errorf("applied SQLite migration changed: %s", e.Name())
			}
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err = tx.ExecContext(ctx, string(body)); err != nil {
			return fmt.Errorf("apply SQLite migration %s: %w", e.Name(), err)
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO schema_migrations (name,checksum) VALUES (?,?)", e.Name(), sum); err != nil {
			return err
		}
	}
	var broken int
	if err = tx.QueryRowContext(ctx, "SELECT count(*) FROM pragma_foreign_key_check").Scan(&broken); err != nil {
		return err
	}
	if broken != 0 {
		return fmt.Errorf("SQLite foreign key violations: %d", broken)
	}
	return tx.Commit()
}
