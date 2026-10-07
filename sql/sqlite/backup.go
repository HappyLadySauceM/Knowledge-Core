package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
)

// Backup creates a consistent SQLite snapshot without copying a live database or WAL file.
// Backup 创建一致的 SQLite 快照，不直接复制正在使用的数据库或 WAL 文件。
func Backup(ctx context.Context, db *sql.DB, destination string) (resultErr error) {
	absolute, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(absolute, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = file.Close(); err != nil {
		return errors.Join(err, os.Remove(absolute))
	}
	defer func() {
		if resultErr != nil {
			resultErr = errors.Join(resultErr, os.Remove(absolute))
		}
	}()
	_, err = db.ExecContext(ctx, "VACUUM INTO ?", absolute)
	return err
}
