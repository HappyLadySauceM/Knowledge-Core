package config

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// DatabaseConfig contains resolved PostgreSQL connectivity and pool settings.
// DatabaseConfig 保存解析后的 PostgreSQL 连接与连接池配置。
type DatabaseConfig struct {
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

// Validate checks PostgreSQL connection details, TLS mode, pool limits, and lifetimes.
// Validate 校验 PostgreSQL 连接信息、TLS 模式、连接池边界和连接寿命。
func (c DatabaseConfig) Validate() error {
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
