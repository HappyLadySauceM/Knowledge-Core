package database

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

var ErrSQLiteMaintenanceBusy = errors.New("SQLite is in use; stop all API and background processes before maintenance")

// AcquireSQLiteMaintenance shares the service lifetime lock or exclusively guards offline backup/restore.
// AcquireSQLiteMaintenance 为服务生命周期取得共享锁，或为离线备份/恢复取得独占锁；锁文件不删除以避免 inode 竞争。
func AcquireSQLiteMaintenance(path string, exclusive bool) (io.Closer, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err = os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	if info, e := os.Lstat(absolute); e == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0) {
		return nil, errors.New("SQLite maintenance requires a regular, non-symlink database path")
	} else if e != nil && !errors.Is(e, os.ErrNotExist) {
		return nil, e
	}
	lockPath := filepath.Join(parent, filepath.Base(absolute)) + ".maintenance.lock"
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = lockSQLiteFile(file, exclusive); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("%w: %v", ErrSQLiteMaintenanceBusy, err)
	}
	return file, nil
}
