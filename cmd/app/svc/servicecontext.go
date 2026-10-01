// Package svc owns database and cache connections for one running API process.
// Package svc 管理单个 API 进程的数据库和缓存连接。
package svc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strconv"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
)

// ServiceContext groups dependencies shared by handlers and health probes.
// ServiceContext 聚合处理器与健康检查共用的依赖。
type ServiceContext struct {
	DB    *gorm.DB
	Cache *redis.Client
	SQL   *sql.DB
}

// NewServiceContext connects to PostgreSQL and Redis within one bounded startup period.
// NewServiceContext 在统一的启动期限内连接 PostgreSQL 和 Redis。
//
// Parameters are the parent startup context and a validated runtime configuration. Both health checks share StartupTimeout.
// 参数为启动上下文与已校验的运行配置；两个依赖的连接检查共用 StartupTimeout。
//
// Returns a resource-owning service context or a wrapped error after closing any partial connections.
// 成功时返回负责管理资源的服务上下文；失败时会关闭已创建的连接并返回包装错误。
//
// Example:
//
//	service, err := svc.NewServiceContext(ctx, cfg)
//	if err != nil {
//		return err
//	}
//	defer service.Close()
//
// 示例：
//
//	service, err := svc.NewServiceContext(ctx, cfg)
//	if err != nil {
//		return err
//	}
//	defer service.Close()
func NewServiceContext(parent context.Context, cfg config.Config) (*ServiceContext, error) {
	if parent == nil {
		return nil, errors.New("startup context is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid service configuration: %w", err)
	}
	ctx, cancel := context.WithTimeout(parent, cfg.Server.StartupTimeout)
	defer cancel()

	db, err := gorm.Open(postgres.Open(database.PostgreSQLDSN(cfg.Database)), &gorm.Config{
		DisableAutomaticPing: true,
		Logger:               logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open PostgreSQL connection pool: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get PostgreSQL connection pool: %w", err)
	}
	sqlDB.SetMaxOpenConns(cfg.Database.MaxOpenConns)
	sqlDB.SetMaxIdleConns(cfg.Database.MaxIdleConns)
	sqlDB.SetConnMaxLifetime(cfg.Database.ConnMaxLifetime)
	sqlDB.SetConnMaxIdleTime(cfg.Database.ConnMaxIdleTime)

	cache := redis.NewClient(&redis.Options{
		ContextTimeoutEnabled: true,
		Addr:                  net.JoinHostPort(cfg.Cache.Host, strconv.Itoa(cfg.Cache.Port)),
		Password:              cfg.Cache.Password,
		DB:                    cfg.Cache.DB,
		PoolSize:              cfg.Cache.PoolSize,
		MinIdleConns:          cfg.Cache.MinIdleConns,
		DialTimeout:           cfg.Cache.DialTimeout,
		ReadTimeout:           cfg.Cache.ReadTimeout,
		WriteTimeout:          cfg.Cache.WriteTimeout,
		PoolTimeout:           cfg.Cache.PoolTimeout,
	})

	type probeResult struct {
		dependency string
		err        error
	}
	results := make(chan probeResult, 2)
	go func() { results <- probeResult{dependency: "PostgreSQL", err: sqlDB.PingContext(ctx)} }()
	go func() { results <- probeResult{dependency: "Redis", err: cache.Ping(ctx).Err()} }()
	var probeErrors []error
	for range 2 {
		result := <-results
		if result.err != nil {
			probeErrors = append(probeErrors, fmt.Errorf("connect to %s: %w", result.dependency, result.err))
		}
	}
	if err := errors.Join(probeErrors...); err != nil {
		return nil, errors.Join(err, sqlDB.Close(), cache.Close())
	}
	return &ServiceContext{DB: db, Cache: cache, SQL: sqlDB}, nil
}

// CheckReady verifies both dependencies concurrently under the caller's deadline.
// CheckReady 在调用者的期限内并发检查两个依赖。
//
// Parameters contain the caller's request-scoped context. The method returns a combined error if either connection fails.
// 参数为本次请求使用的 context；任一依赖连接失败时返回聚合错误。
func (s *ServiceContext) CheckReady(ctx context.Context) error {
	if s == nil || s.SQL == nil || s.Cache == nil {
		return errors.New("service dependencies are not initialized")
	}
	type probeResult struct{ err error }
	results := make(chan probeResult, 2)
	go func() { results <- probeResult{err: s.SQL.PingContext(ctx)} }()
	go func() { results <- probeResult{err: s.Cache.Ping(ctx).Err()} }()
	var errs []error
	for range 2 {
		result := <-results
		if result.err != nil {
			errs = append(errs, result.err)
		}
	}
	return errors.Join(errs...)
}

// Close releases every initialized connection pool and preserves close failures.
// Close 释放所有已初始化的连接池并汇总关闭错误。
//
// No arguments are required. Returns nil when all pools close successfully; repeated closure is safe.
// 无需额外参数；所有连接池关闭成功时返回 nil，重复关闭亦可安全处理。
func (s *ServiceContext) Close() error {
	if s == nil {
		return nil
	}
	var errs []error
	if s.SQL != nil {
		errs = append(errs, s.SQL.Close())
	}
	if s.Cache != nil {
		errs = append(errs, s.Cache.Close())
	}
	return errors.Join(errs...)
}
