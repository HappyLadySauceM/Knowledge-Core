package database

import (
	"net/url"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
)

// TestPostgreSQLDSNEscapesEachURLComponent prevents credentials and database names from corrupting DSNs.
// TestPostgreSQLDSNEscapesEachURLComponent 验证用户名、密码和数据库名称都经过 URL 转义。
func TestPostgreSQLDSNEscapesEachURLComponent(t *testing.T) {
	cfg := config.DatabaseConfig(options.NewPostgreSQLOptions())
	cfg.User = "reader@local"
	cfg.Password = "secret/a?b#c"
	cfg.Name = "notes/archive"
	dsn := PostgreSQLDSN(cfg)
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse generated DSN: %v", err)
	}
	username := u.User.Username()
	password, _ := u.User.Password()
	if username != cfg.User || password != cfg.Password || u.Path != "/"+cfg.Name || u.Query().Get("sslmode") != cfg.SSLMode {
		t.Fatalf("DSN failed round trip: host=%s path=%s sslmode=%s", u.Host, u.Path, u.Query().Get("sslmode"))
	}
}
