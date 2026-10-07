package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// DatabaseConfig selects SQLite persistence or optional PostgreSQL connectivity.
// DatabaseConfig 选择 SQLite 持久化或可选的 PostgreSQL 连接。
type DatabaseConfig struct {
	Driver          string        `mapstructure:"driver"`
	Path            string        `mapstructure:"path"`
	Host            string        `mapstructure:"host"`
	Port            int           `mapstructure:"port"`
	User            string        `mapstructure:"user"`
	Password        string        `mapstructure:"password"`
	Name            string        `mapstructure:"name"`
	SSLMode         string        `mapstructure:"ssl-mode"`
	MaxIdleConns    int           `mapstructure:"max-idle-conns"`
	MaxOpenConns    int           `mapstructure:"max-open-conns"`
	ConnMaxLifetime time.Duration `mapstructure:"conn-max-lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn-max-idle-time"`
}

// Validate checks settings for the selected persistent database driver.
// Validate 校验所选持久化数据库驱动的配置。
func (c DatabaseConfig) Validate() error {
	if c.Driver == "sqlite" {
		if strings.TrimSpace(c.Path) == "" || strings.ContainsAny(c.Path, "?\x00") || c.Path == ":memory:" {
			return errors.New("database.path must be a persistent SQLite file path")
		}
		return nil
	}
	if c.Driver != "postgres" {
		return errors.New("database.driver must be sqlite or postgres")
	}
	var errs []error
	if strings.TrimSpace(c.Host) == "" || strings.TrimSpace(c.User) == "" || strings.TrimSpace(c.Name) == "" {
		errs = append(errs, errors.New("database.host, database.user, and database.name are required"))
	}
	if !validPort(c.Port) {
		errs = append(errs, fmt.Errorf("database.port must be between 1 and 65535: %d", c.Port))
	}
	switch c.SSLMode {
	case "disable", "allow", "prefer", "require", "verify-ca", "verify-full":
	default:
		errs = append(errs, fmt.Errorf("database.ssl-mode is invalid: %q", c.SSLMode))
	}
	if c.MaxOpenConns <= 0 || c.MaxIdleConns < 0 || c.MaxIdleConns > c.MaxOpenConns {
		errs = append(errs, fmt.Errorf("database pool requires 0 <= max-idle-conns <= max-open-conns and max-open-conns > 0: %d/%d", c.MaxIdleConns, c.MaxOpenConns))
	}
	if c.ConnMaxLifetime <= 0 || c.ConnMaxIdleTime <= 0 {
		errs = append(errs, errors.New("database connection lifetime settings must be positive"))
	}
	return errors.Join(errs...)
}

// validPort reports whether port is a usable TCP port.
// validPort 判断端口是否为可用的 TCP 端口。
func validPort(port int) bool {
	return port >= 1 && port <= 65535
}
