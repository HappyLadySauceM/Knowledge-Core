package app

import (
	"context"
	"database/sql"
	"errors"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
)

func verifySQLiteIntegrity(ctx context.Context, pool *sql.DB) error {
	var result string
	if err := pool.QueryRowContext(ctx, "PRAGMA quick_check").Scan(&result); err != nil || result != "ok" {
		return errors.Join(errors.New("SQLite snapshot integrity check failed"), err)
	}
	rows, err := pool.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	broken := rows.Next()
	err = errors.Join(rows.Err(), rows.Close())
	if broken || err != nil {
		return errors.Join(errors.New("SQLite snapshot foreign-key check failed"), err)
	}
	return nil
}

// verifyRestoredInventory proves the manifest neither omits nor invents a required generation from the actual database.
// verifyRestoredInventory 核对实际数据库所需代次，防止清单漏列或虚构对象；只读完整快照，不产生 WAL/SHM。
func verifyRestoredInventory(ctx context.Context, path string, manifest backupManifest) (resultErr error) {
	db, pool, err := database.OpenSQLiteSnapshot(ctx, path)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, pool.Close()) }()
	if err = verifySQLiteIntegrity(ctx, pool); err != nil {
		return err
	}
	store := assembly.MediaBackupReader(db)
	index := 0
	after := ""
	for {
		objects, err := store.BackupObjects(ctx, after, 500)
		if err != nil {
			return err
		}
		if len(objects) == 0 {
			break
		}
		for _, object := range objects {
			if index >= len(manifest.Objects) || manifest.Objects[index] != object {
				return errors.New("archive manifest does not match database generations")
			}
			after = object.Key
			index++
		}
	}
	if index != len(manifest.Objects) {
		return errors.New("archive manifest contains unreferenced generations")
	}
	return nil
}
