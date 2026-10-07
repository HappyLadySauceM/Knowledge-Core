package database

import (
	"database/sql"
	"gorm.io/gorm"
)

// SnapshotOptions requests repeatable reads using the dialect's supported isolation.
// SnapshotOptions 使用数据库方言支持的隔离级别请求可重复读取。
func SnapshotOptions(dialect gorm.Dialector) *sql.TxOptions {
	if dialect.Name() == "sqlite" {
		return &sql.TxOptions{ReadOnly: true}
	}
	return &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true}
}
