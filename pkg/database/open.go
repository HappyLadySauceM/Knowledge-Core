package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/glebarez/sqlite"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open prepares persistent storage and a bounded pool, without running migrations.
// Open 准备持久化存储和有界连接池，不执行迁移。
// SQLite initialization opens a connection under ctx; PostgreSQL probing belongs to the caller.
// SQLite 初始化在 ctx 期限内打开连接；PostgreSQL 连接探测由调用方执行。
// The caller owns the returned pool; on failure all acquired resources are closed.
// 调用方负责关闭返回的连接池；失败时关闭已获取的资源。
func Open(ctx context.Context, cfg config.DatabaseConfig) (*gorm.DB, *sql.DB, error) {
	if ctx == nil {
		return nil, nil, errors.New("database context is required")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	var dialector gorm.Dialector
	var pool *sql.DB
	if cfg.Driver == "sqlite" {
		absolute, err := filepath.Abs(cfg.Path)
		if err != nil {
			return nil, nil, err
		}
		if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
			return nil, nil, err
		}
		file, err := os.OpenFile(absolute, os.O_CREATE|os.O_RDWR, 0600)
		if err != nil {
			return nil, nil, err
		}
		if err := errors.Join(file.Chmod(0600), file.Close()); err != nil {
			return nil, nil, err
		}
		path := filepath.ToSlash(absolute)
		if !strings.HasPrefix(path, "/") {
			path = "/" + path
		}
		uri := url.URL{Scheme: "file", Path: path}
		query := url.Values{"_pragma": {"foreign_keys(1)", "journal_mode(WAL)", "busy_timeout(5000)"}, "_txlock": {"immediate"}}
		uri.RawQuery = query.Encode()
		pool = sql.OpenDB(sqliteConnector{dsn: uri.String()})
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
		if err := pool.PingContext(ctx); err != nil {
			return nil, nil, errors.Join(err, pool.Close())
		}
		dialector = &sqlite.Dialector{Conn: pool}
	} else {
		var err error
		pool, err = sql.Open("pgx", PostgreSQLDSN(cfg))
		if err != nil {
			return nil, nil, fmt.Errorf("open PostgreSQL pool: %w", err)
		}
		dialector = postgres.New(postgres.Config{Conn: pool})
	}
	db, err := gorm.Open(dialector, &gorm.Config{DisableAutomaticPing: true, TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		err = errors.Join(err, pool.Close())
		return nil, nil, fmt.Errorf("open database pool: %w", err)
	}
	if cfg.Driver == "sqlite" {
		pool.SetMaxOpenConns(1)
		pool.SetMaxIdleConns(1)
	} else {
		pool.SetMaxOpenConns(cfg.MaxOpenConns)
		pool.SetMaxIdleConns(cfg.MaxIdleConns)
		pool.SetConnMaxLifetime(cfg.ConnMaxLifetime)
		pool.SetConnMaxIdleTime(cfg.ConnMaxIdleTime)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, errors.Join(err, pool.Close())
	}
	return db, pool, nil
}
