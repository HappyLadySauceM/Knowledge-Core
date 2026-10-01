// Package database contains shared, secret-safe PostgreSQL connection helpers.
// Package database 提供共享且不会记录敏感信息的 PostgreSQL 连接辅助函数。
package database

import (
	"net"
	"net/url"
	"strconv"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
)

// PostgreSQLDSN builds a URL-encoded PostgreSQL DSN from validated settings.
// PostgreSQLDSN 根据已校验的配置生成正确转义的 PostgreSQL URL。
//
// Parameters are validated connection settings. The returned URL safely escapes credentials and the database name.
// 参数为经过校验的连接设置；返回的 URL 会正确转义凭据与数据库名称。
//
// Example:
//
//	cfg := config.DatabaseConfig{Host: "127.0.0.1", Port: 5433, User: "app", Name: "knowledge"}
//	conn, err := pgx.Connect(ctx, database.PostgreSQLDSN(cfg))
//	if err != nil {
//		return err
//	}
//	defer conn.Close(context.Background())
//
// 示例：
//
//	cfg := config.DatabaseConfig{Host: "127.0.0.1", Port: 5433, User: "app", Name: "knowledge"}
//	conn, err := pgx.Connect(ctx, database.PostgreSQLDSN(cfg))
//	if err != nil {
//		return err
//	}
//	defer conn.Close(context.Background())
func PostgreSQLDSN(cfg config.DatabaseConfig) string {
	path := "/" + cfg.Name
	escapedPath := "/" + url.PathEscape(cfg.Name)
	u := &url.URL{
		Scheme:  "postgres",
		User:    url.UserPassword(cfg.User, cfg.Password),
		Host:    net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Path:    path,
		RawPath: escapedPath,
	}
	query := url.Values{}
	query.Set("sslmode", cfg.SSLMode)
	u.RawQuery = query.Encode()
	return u.String()
}
