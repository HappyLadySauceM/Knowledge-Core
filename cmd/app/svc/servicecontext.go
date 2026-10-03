// Package svc owns database and cache connections for one running API process.
// Package svc 管理单个 API 进程的数据库和缓存连接。
package svc

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	idapp "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/integration"
	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	orgapp "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
)

// ServiceContext groups dependencies shared by handlers and health probes.
// ServiceContext 聚合处理器与健康检查共用的依赖。
type ServiceContext struct {
	DB            *gorm.DB
	Cache         *redis.Client
	SQL           *sql.DB
	Identity      *idapp.Service
	Organization  *orgapp.Service
	Notification  *notificationapp.Service
	metrics       *notificationinfra.Metrics
	metricsAddr   string
	metricsServer *http.Server
	metricsDone   chan struct{}
	workerCancel  context.CancelFunc
	workerDone    chan struct{}
	workerMu      sync.Mutex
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
		TranslateError:       true,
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
	service := &ServiceContext{DB: db, Cache: cache, SQL: sqlDB}
	if cfg.Identity.Enabled {
		key, err := base64.StdEncoding.DecodeString(cfg.Notification.PayloadEncryptionKey)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("decode notification payload encryption key: %w", err), sqlDB.Close(), cache.Close())
		}
		outbox := notificationapp.NewTransactionalOutbox(notificationinfra.NewDeliveryWork(db))
		metrics, err := notificationinfra.NewMetrics()
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure notification metrics: %w", err), sqlDB.Close(), cache.Close())
		}
		mailer, err := notificationinfra.NewSMTPTransport(notificationinfra.SMTPOptions{
			Host:                 cfg.Notification.SMTPHost,
			Port:                 cfg.Notification.SMTPPort,
			Username:             cfg.Notification.SMTPUsername,
			Password:             cfg.Notification.SMTPPassword,
			From:                 cfg.Notification.SMTPFrom,
			AllowUnauthenticated: cfg.Notification.SMTPAllowUnauthenticated,
			Timeout:              cfg.Notification.SendTimeout,
		})
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure SMTP transport: %w", err), sqlDB.Close(), cache.Close())
		}
		notificationService, err := notificationapp.NewService(outbox, mailer, key, notificationapp.WorkerConfig{
			WorkerCount:  cfg.Notification.WorkerCount,
			PollInterval: cfg.Notification.PollInterval,
			SendTimeout:  cfg.Notification.SendTimeout,
		}, metrics)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure notification services: %w", err), sqlDB.Close(), cache.Close())
		}
		var github idapp.GitHubProvider
		if cfg.Identity.GitHubClientID != "" {
			github = idinfra.NewGitHubClient(cfg.Identity.GitHubClientID, cfg.Identity.GitHubSecret, cfg.Identity.GitHubCallback)
		}
		identityStore := idinfra.NewStore(db, cache)
		identityService, err := idapp.New(idapp.Dependencies{Accounts: identityStore, Sessions: identityStore, Tokens: identityStore, Flows: identityStore, Work: integration.NewIdentityWork(db), Passwords: idinfra.NewPasswords(), EmailPreparer: notificationService, GitHub: github}, cfg.Identity.WebBaseURL, cfg.Identity.SessionIdleTTL, cfg.Identity.SessionMaxTTL)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure identity services: %w", err), sqlDB.Close(), cache.Close())
		}
		organizationStore := orginfra.NewStore(db)
		organizationService, err := orgapp.New(orgapp.Dependencies{Work: integration.NewOrganizationWork(db), Queries: organizationStore, Invitations: organizationStore, Directory: identityStore, EmailPreparer: notificationService}, cfg.Identity.WebBaseURL)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("configure organization services: %w", err), sqlDB.Close(), cache.Close())
		}
		service.Identity, service.Organization, service.Notification = identityService, organizationService, notificationService
		service.metrics, service.metricsAddr = metrics, cfg.Notification.MetricsListenAddress
	}
	return service, nil
}

// Start launches the bounded notification worker when notification dependencies are configured.
// Start 在通知依赖已配置时启动有界通知 worker。
func (s *ServiceContext) Start(ctx context.Context, log *slog.Logger) error {
	if s == nil || ctx == nil {
		return errors.New("service context and run context are required")
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	if s.Notification == nil {
		return nil
	}
	if s.workerCancel != nil {
		return errors.New("service workers already started")
	}
	if s.metrics == nil || s.metricsAddr == "" {
		return errors.New("notification metrics are not initialized")
	}
	if log == nil {
		log = slog.Default()
	}
	listener, err := net.Listen("tcp", s.metricsAddr)
	if err != nil {
		return fmt.Errorf("listen on notification metrics address: %w", err)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", s.metrics.Handler())
	metricsServer := &http.Server{
		Addr: s.metricsAddr, Handler: mux,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second,
	}
	metricsDone := make(chan struct{})
	s.metricsServer, s.metricsDone = metricsServer, metricsDone
	go func() {
		defer close(metricsDone)
		if err := metricsServer.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("notification metrics server stopped", "error_type", fmt.Sprintf("%T", err))
		}
	}()
	workerCtx, cancel := context.WithCancel(ctx)
	s.workerCancel = cancel
	s.workerDone = make(chan struct{})
	go func() { defer close(s.workerDone); s.Notification.Run(workerCtx, log) }()
	return nil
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
	s.workerMu.Lock()
	cancel, done := s.workerCancel, s.workerDone
	metricsServer, metricsDone := s.metricsServer, s.metricsDone
	s.workerCancel = nil
	s.workerDone = nil
	s.metricsServer = nil
	s.metricsDone = nil
	s.workerMu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
	var errs []error
	if metricsServer != nil {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := metricsServer.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, errors.Join(fmt.Errorf("shut down notification metrics server: %w", err), metricsServer.Close()))
		}
		shutdownCancel()
	}
	if metricsDone != nil {
		<-metricsDone
	}
	if s.SQL != nil {
		errs = append(errs, s.SQL.Close())
	}
	if s.Cache != nil {
		errs = append(errs, s.Cache.Close())
	}
	return errors.Join(errs...)
}
