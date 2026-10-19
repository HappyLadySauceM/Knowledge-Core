package database

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// OpenSQLiteSnapshot reads a completed standalone snapshot without migrations, journaling changes or sidecars.
// OpenSQLiteSnapshot 只读已完成的独立快照，不迁移、不改变日志模式、不产生旁路文件；调用者保证文件在读取期间不可变。
func OpenSQLiteSnapshot(ctx context.Context, path string) (*gorm.DB, *sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, nil, err
	}
	normalized := filepath.ToSlash(absolute)
	if !strings.HasPrefix(normalized, "/") {
		normalized = "/" + normalized
	}
	uri := url.URL{Scheme: "file", Path: normalized}
	uri.RawQuery = url.Values{"mode": {"ro"}, "immutable": {"1"}, "_pragma": {"query_only(1)", "foreign_keys(1)"}}.Encode()
	pool := sql.OpenDB(sqliteConnector{dsn: uri.String()})
	pool.SetMaxOpenConns(1)
	pool.SetMaxIdleConns(1)
	if err = pool.PingContext(ctx); err != nil {
		return nil, nil, errors.Join(err, pool.Close())
	}
	db, err := gorm.Open(&sqlite.Dialector{Conn: pool}, &gorm.Config{DisableAutomaticPing: true, TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		return nil, nil, errors.Join(err, pool.Close())
	}
	return db, pool, nil
}
