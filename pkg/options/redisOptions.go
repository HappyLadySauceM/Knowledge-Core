package options

import (
	"time"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// RedisOptions owns Redis defaults, flags, and environment bindings.
// RedisOptions 管理 Redis 默认值、命令行标志与环境变量绑定。
type RedisOptions struct {
	Driver       string        `mapstructure:"driver"`
	Capacity     int           `mapstructure:"capacity"`
	Host         string        `mapstructure:"host"`
	Port         int           `mapstructure:"port"`
	Password     string        `mapstructure:"password"`
	DB           int           `mapstructure:"db"`
	PoolSize     int           `mapstructure:"pool-size"`
	MinIdleConns int           `mapstructure:"min-idle-conns"`
	DialTimeout  time.Duration `mapstructure:"dial-timeout"`
	ReadTimeout  time.Duration `mapstructure:"read-timeout"`
	WriteTimeout time.Duration `mapstructure:"write-timeout"`
	PoolTimeout  time.Duration `mapstructure:"pool-timeout"`
}

// NewRedisOptions returns Redis defaults for local development.
// NewRedisOptions 返回本地开发环境的 Redis 默认值。
func NewRedisOptions() RedisOptions {
	return RedisOptions{
		Driver: "memory", Capacity: 10000,
		Host:         "127.0.0.1",
		Port:         6380,
		PoolSize:     32,
		MinIdleConns: 4,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  1 * time.Second,
		WriteTimeout: 1 * time.Second,
		PoolTimeout:  2 * time.Second,
	}
}

func (o *RedisOptions) bindings() []optionBinding {
	return []optionBinding{
		{key: "cache.driver", env: "KNOWLEDGE_CORE_CACHE_DRIVER", flag: "cache-driver", usage: "Temporary state driver: memory or redis", value: o.Driver, target: &o.Driver},
		{key: "cache.capacity", env: "KNOWLEDGE_CORE_CACHE_CAPACITY", flag: "memory-capacity", usage: "Maximum in-memory state entries", value: o.Capacity, target: &o.Capacity},
		{key: "cache.host", env: "KNOWLEDGE_CORE_CACHE_HOST", flag: "redis-host", usage: "Redis hostname or IP", value: o.Host, target: &o.Host},
		{key: "cache.port", env: "KNOWLEDGE_CORE_CACHE_PORT", flag: "redis-port", usage: "Redis server port", value: o.Port, target: &o.Port},
		{key: "cache.password", env: "KNOWLEDGE_CORE_CACHE_PASSWORD", flag: "redis-password", usage: "Redis password", value: o.Password, target: &o.Password},
		{key: "cache.db", env: "KNOWLEDGE_CORE_CACHE_DB", flag: "redis-db", usage: "Redis logical database index", value: o.DB, target: &o.DB},
		{key: "cache.pool-size", env: "KNOWLEDGE_CORE_CACHE_POOL_SIZE", flag: "redis-pool-size", usage: "Redis connection pool size", value: o.PoolSize, target: &o.PoolSize},
		{key: "cache.min-idle-conns", env: "KNOWLEDGE_CORE_CACHE_MIN_IDLE_CONNS", flag: "redis-min-idle-conns", usage: "Minimum idle Redis connections", value: o.MinIdleConns, target: &o.MinIdleConns},
		{key: "cache.dial-timeout", env: "KNOWLEDGE_CORE_CACHE_DIAL_TIMEOUT", flag: "redis-dial-timeout", usage: "Redis dial timeout", value: o.DialTimeout, target: &o.DialTimeout},
		{key: "cache.read-timeout", env: "KNOWLEDGE_CORE_CACHE_READ_TIMEOUT", flag: "redis-read-timeout", usage: "Redis read timeout", value: o.ReadTimeout, target: &o.ReadTimeout},
		{key: "cache.write-timeout", env: "KNOWLEDGE_CORE_CACHE_WRITE_TIMEOUT", flag: "redis-write-timeout", usage: "Redis write timeout", value: o.WriteTimeout, target: &o.WriteTimeout},
		{key: "cache.pool-timeout", env: "KNOWLEDGE_CORE_CACHE_POOL_TIMEOUT", flag: "redis-pool-timeout", usage: "Redis pool wait timeout", value: o.PoolTimeout, target: &o.PoolTimeout},
	}
}

// AddFlags registers Redis flags on the supplied flag set.
// AddFlags 在指定标志集合上注册 Redis 参数。
func (o *RedisOptions) AddFlags(fs *pflag.FlagSet) {
	addFlags(fs, o.bindings())
}

// BindViper registers Redis defaults and explicit environment variable names.
// BindViper 注册 Redis 默认值与显式环境变量名。
func (o *RedisOptions) BindViper(v *viper.Viper) error {
	return bindDefaultsAndEnv(v, o.bindings())
}

// BindFlags maps registered Redis flags to their configuration keys.
// BindFlags 将已注册的 Redis 标志映射到对应配置键。
func (o *RedisOptions) BindFlags(v *viper.Viper, fs *pflag.FlagSet) error {
	return bindFlags(v, fs, o.bindings())
}
