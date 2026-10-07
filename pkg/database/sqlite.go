package database

import (
	"context"
	"database/sql/driver"
	"errors"

	gosqlite "github.com/glebarez/go-sqlite"
)

type sqliteConnector struct{ dsn string }

func (c sqliteConnector) Driver() driver.Driver { return &sqliteDriver{} }
func (c sqliteConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.Driver().Open(c.dsn)
}

type sqliteDriver struct{ gosqlite.Driver }

func (d *sqliteDriver) Open(dsn string) (driver.Conn, error) {
	c, err := d.Driver.Open(dsn)
	if err != nil {
		return nil, err
	}
	contextConnection, ok := c.(sqliteContextConnection)
	if !ok {
		return nil, errors.Join(errors.New("SQLite driver lacks context-aware operations"), c.Close())
	}
	return &sqliteConnection{sqliteContextConnection: contextConnection}, nil
}

// sqliteContextConnection preserves context-aware driver operations when wrapping transactions.
// sqliteContextConnection 在包装事务时保留驱动的 context 感知操作。
type sqliteContextConnection interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.Pinger
}

type sqliteConnection struct {
	sqliteContextConnection
	broken bool
}

func (c *sqliteConnection) IsValid() bool { return !c.broken }
func (c *sqliteConnection) Begin() (driver.Tx, error) {
	tx, err := c.sqliteContextConnection.Begin()
	if err != nil {
		return nil, err
	}
	return &sqliteTransaction{Tx: tx, connection: c}, nil
}
func (c *sqliteConnection) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	tx, err := c.sqliteContextConnection.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &sqliteTransaction{Tx: tx, connection: c}, nil
}

type sqliteTransaction struct {
	driver.Tx
	connection *sqliteConnection
}

// Commit rolls back a failed SQLite COMMIT before database/sql returns the connection to its pool.
// Commit 在失败的 SQLite COMMIT 后回滚，避免 database/sql 将未结束事务的连接归还池中。
// If rollback also fails, Validator discards the connection rather than reusing uncertain state.
// 若回滚也失败，Validator 丢弃连接，避免复用状态不确定的连接。
func (t *sqliteTransaction) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		rollbackErr := t.Tx.Rollback()
		if rollbackErr != nil {
			t.connection.broken = true
		}
		return errors.Join(err, rollbackErr)
	}
	return nil
}

func (t *sqliteTransaction) Rollback() error {
	err := t.Tx.Rollback()
	if err != nil {
		t.connection.broken = true
	}
	return err
}
