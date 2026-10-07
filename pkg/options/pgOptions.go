package options

import (
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// PostgreSQLOptions owns PostgreSQL defaults, flags, and environment bindings.
// PostgreSQLOptions 管理 PostgreSQL 默认值、命令行标志与环境变量绑定。
type PostgreSQLOptions struct {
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

// NewPostgreSQLOptions returns PostgreSQL defaults for local development.
// NewPostgreSQLOptions 返回本地开发环境的 PostgreSQL 默认值。
func NewPostgreSQLOptions() PostgreSQLOptions {
	return PostgreSQLOptions{
		Driver: "sqlite", Path: "data/knowledge-core.db",
		Host:            "127.0.0.1",
		Port:            5433,
		User:            "knowledge_core",
		Password:        "knowledge_core_local",
		Name:            "knowledge_core",
		SSLMode:         "disable",
		MaxIdleConns:    10,
		MaxOpenConns:    50,
		ConnMaxLifetime: time.Hour,
		ConnMaxIdleTime: 5 * time.Minute,
	}
}

func (o *PostgreSQLOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "database.driver", env: "KNOWLEDGE_CORE_DATABASE_DRIVER", flag: "database-driver", usage: "Storage driver: sqlite or postgres", value: o.Driver, target: &o.Driver},
		{key: "database.path", env: "KNOWLEDGE_CORE_DATABASE_PATH", flag: "sqlite-path", usage: "SQLite database file", value: o.Path, target: &o.Path},
		{key: "database.host", env: "KNOWLEDGE_CORE_DATABASE_HOST", flag: "postgres-host", usage: "PostgreSQL hostname or IP", value: o.Host, target: &o.Host},
		{key: "database.port", env: "KNOWLEDGE_CORE_DATABASE_PORT", flag: "postgres-port", usage: "PostgreSQL server port", value: o.Port, target: &o.Port},
		{key: "database.user", env: "KNOWLEDGE_CORE_DATABASE_USER", flag: "postgres-user", usage: "PostgreSQL user name", value: o.User, target: &o.User},
		{key: "database.password", env: "KNOWLEDGE_CORE_DATABASE_PASSWORD", flag: "postgres-password", usage: "PostgreSQL password", value: o.Password, target: &o.Password},
		{key: "database.name", env: "KNOWLEDGE_CORE_DATABASE_NAME", flag: "postgres-name", usage: "PostgreSQL database name", value: o.Name, target: &o.Name},
		{key: "database.ssl-mode", env: "KNOWLEDGE_CORE_DATABASE_SSL_MODE", flag: "postgres-ssl-mode", usage: "PostgreSQL SSL mode", value: o.SSLMode, target: &o.SSLMode},
		{key: "database.max-idle-conns", env: "KNOWLEDGE_CORE_DATABASE_MAX_IDLE_CONNS", flag: "postgres-max-idle-conns", usage: "Maximum idle PostgreSQL connections", value: o.MaxIdleConns, target: &o.MaxIdleConns},
		{key: "database.max-open-conns", env: "KNOWLEDGE_CORE_DATABASE_MAX_OPEN_CONNS", flag: "postgres-max-open-conns", usage: "Maximum open PostgreSQL connections", value: o.MaxOpenConns, target: &o.MaxOpenConns},
		{key: "database.conn-max-lifetime", env: "KNOWLEDGE_CORE_DATABASE_CONN_MAX_LIFETIME", flag: "postgres-conn-max-lifetime", usage: "Maximum PostgreSQL connection lifetime", value: o.ConnMaxLifetime, target: &o.ConnMaxLifetime},
		{key: "database.conn-max-idle-time", env: "KNOWLEDGE_CORE_DATABASE_CONN_MAX_IDLE_TIME", flag: "postgres-conn-max-idle-time", usage: "Maximum idle PostgreSQL connection time", value: o.ConnMaxIdleTime, target: &o.ConnMaxIdleTime},
	}
}

// AddFlags registers PostgreSQL flags on the supplied flag set.
// AddFlags 在指定标志集合上注册 PostgreSQL 参数。
func (o *PostgreSQLOptions) AddFlags(fs *pflag.FlagSet) {
	addFlags(fs, o.bindings())
}

// BindViper registers PostgreSQL defaults and explicit environment variable names.
// BindViper 注册 PostgreSQL 默认值与显式环境变量名。
func (o *PostgreSQLOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered PostgreSQL flags to their configuration keys.
// BindFlags 将已注册的 PostgreSQL 标志映射到对应配置键。
func (o *PostgreSQLOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
