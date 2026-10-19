// Package svc owns database and cache connections for one running API process.
// Package svc 管理单个 API 进程的数据库和缓存连接。
package svc

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	notificationcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agentapp "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	executionapp "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	idapp "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	mediaapp "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediainfra "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	orgapp "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/mail"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

// ServiceContext groups dependencies shared by handlers and health probes.
// ServiceContext 聚合处理器与健康检查共用的依赖。
type ServiceContext struct {
	Observability    *observability.Runtime
	DB               *gorm.DB
	Cache            ephemeral.Store
	SQL              *sql.DB
	maintenanceLease io.Closer
	Knowledge        *knowledge.Service
	Collaboration    *collaboration.Service
	Content          *content.Service
	Media            *mediaapp.Service
	Agent            *agentapp.Service
	Execution        *executionapp.Service
	mediaBytes       mediaapp.BlobStore
	Identity         *idapp.Service
	Organization     *orgapp.Service
	Notification     *notificationapp.Service
	workerCancel     context.CancelFunc
	workerDone       chan struct{}
	workerMu         sync.Mutex
	closed           bool
	closeOnce        sync.Once
	closeErr         error
}

// NewServiceContext opens the selected database and temporary-state backends within one startup deadline.
// NewServiceContext 在统一启动期限内打开所选数据库与临时状态后端。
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
func NewServiceContext(parent context.Context, cfg config.Config) (result *ServiceContext, initErr error) {
	if parent == nil {
		return nil, errors.New("startup context is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid service configuration: %w", err)
	}
	ctx, cancel := context.WithTimeout(parent, cfg.Server.StartupTimeout)
	defer cancel()

	telemetry, err := observability.New(ctx, cfg.Observability, version.Version)
	if err != nil {
		return nil, err
	}
	service := &ServiceContext{Observability: telemetry}
	defer func() {
		if initErr != nil {
			initErr = errors.Join(initErr, service.Close())
		}
	}()
	if cfg.Database.Driver == "sqlite" {
		service.maintenanceLease, err = database.AcquireSQLiteMaintenance(cfg.Database.Path, false)
		if err != nil {
			return nil, err
		}
	}
	db, sqlDB, err := database.Open(ctx, cfg.Database)
	if err != nil {
		return nil, err
	}
	service.DB, service.SQL = db, sqlDB
	if err := telemetry.InstrumentDatabase(db); err != nil {
		return nil, err
	}
	if err := telemetry.ObservePool(sqlDB); err != nil {
		return nil, err
	}
	if cfg.Database.Driver == "sqlite" {
		if err := sqlitemigrations.Apply(ctx, sqlDB); err != nil {
			return nil, err
		}
	}

	var cache ephemeral.Store
	if cfg.Cache.Driver == "memory" {
		cache = ephemeral.NewMemory(cfg.Cache.Capacity)
	} else {
		client := redis.NewClient(&redis.Options{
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

		telemetry.InstrumentRedis(client)
		cache = ephemeral.NewRedis(client)
	}
	service.Cache = cache
	cache, err = telemetry.InstrumentEphemeral(cache)
	if err != nil {
		return nil, err
	}
	service.Cache = cache
	type probeResult struct {
		dependency string
		err        error
	}
	results := make(chan probeResult, 2)
	go func() { results <- probeResult{dependency: cfg.Database.Driver, err: sqlDB.PingContext(ctx)} }()
	go func() { results <- probeResult{dependency: cfg.Cache.Driver, err: cache.Ping(ctx)} }()
	var probeErrors []error
	for range 2 {
		result := <-results
		if result.err != nil {
			probeErrors = append(probeErrors, fmt.Errorf("connect to %s: %w", result.dependency, result.err))
		}
	}
	if err := errors.Join(probeErrors...); err != nil {
		return nil, err
	}
	if err := orgapp.ValidateDeployment(ctx, orginfra.NewStore(db)); err != nil {
		return nil, fmt.Errorf("validate organization deployment: %w", err)
	}
	service.Content = content.New(assembly.NewContentWork(db, telemetry), contentinfra.NewStore(db))
	service.Knowledge = knowledge.New(assembly.NewKnowledgeWork(db, telemetry, cfg.Execution.Capacity))
	var replyCapacity int64
	if cfg.Identity.Enabled {
		replyCapacity = cfg.Execution.WithDefaults().Capacity
	}
	service.Collaboration = collaboration.New(assembly.NewCollaborationWork(db, telemetry, replyCapacity))
	policy, err := agentinfra.NewPolicy(cfg.Agent.AllowedEndpoints)
	if err != nil {
		return nil, err
	}
	var keys agentapp.Credentials
	if cfg.Agent.MasterKey != "" {
		keys, err = agentinfra.NewCredentials(cfg.Agent.MasterKey)
		if err != nil {
			return nil, err
		}
	}
	models := agentinfra.NewModels(policy)
	service.Agent = agentapp.New(assembly.NewAgentWork(db, telemetry), keys, models, policy)
	if cfg.Media.Driver == "local" {
		bytes, openErr := mediainfra.NewLocalBytes(cfg.Media.LocalRoot)
		if openErr != nil {
			return nil, openErr
		}
		service.mediaBytes = bytes
	} else {
		bytes, openErr := mediainfra.NewS3Bytes(ctx, mediainfra.S3Options{Endpoint: cfg.Media.S3Endpoint, Bucket: cfg.Media.S3Bucket, Region: cfg.Media.S3Region, AccessKey: cfg.Media.S3AccessKey, SecretKey: cfg.Media.S3SecretKey, Secure: cfg.Media.S3Secure})
		if openErr != nil {
			return nil, openErr
		}
		service.mediaBytes = bytes
	}
	service.Media, err = mediaapp.New(assembly.NewMediaWork(db, telemetry), service.mediaBytes, mediaapp.Limits{MaxFileBytes: cfg.Media.MaxFileBytes, QuotaBytes: cfg.Media.QuotaBytes, UploadTimeout: cfg.Media.UploadTimeout})
	if err != nil {
		return nil, err
	}
	if cfg.Identity.Enabled {
		limits := cfg.Execution.WithDefaults()
		service.Execution, err = executionapp.New(assembly.NewExecutionWork(db, telemetry, service.mediaBytes, mediaapp.Limits{MaxFileBytes: cfg.Media.MaxFileBytes, QuotaBytes: cfg.Media.QuotaBytes, UploadTimeout: cfg.Media.UploadTimeout}), agentinfra.NewRuntime(assembly.NewAgentWork(db, telemetry), keys, models), service.Media, executionapp.Limits{Concurrency: limits.Concurrency, Capacity: limits.Capacity, Lease: limits.Lease, Timeout: limits.Timeout})
		if err != nil {
			return nil, err
		}
	}
	if cfg.Identity.Enabled {
		var preparer notificationcontracts.EmailPreparer = disabledEmail{}
		if cfg.Notification.Enabled {
			key, err := base64.StdEncoding.DecodeString(cfg.Notification.PayloadEncryptionKey)
			if err != nil {
				return nil, fmt.Errorf("decode notification payload encryption key: %w", err)
			}
			outbox := notificationapp.NewTransactionalOutbox(notificationinfra.NewDeliveryWork(db))
			mailer, err := mail.NewSMTPTransport(mail.SMTPOptions{
				Tracer:               telemetry.ClientScope("smtp"),
				Host:                 cfg.Notification.SMTPHost,
				Port:                 cfg.Notification.SMTPPort,
				Username:             cfg.Notification.SMTPUsername,
				Password:             cfg.Notification.SMTPPassword,
				From:                 cfg.Notification.SMTPFrom,
				AllowUnauthenticated: cfg.Notification.SMTPAllowUnauthenticated,
				Timeout:              cfg.Notification.SendTimeout,
			})
			if err != nil {
				return nil, fmt.Errorf("configure SMTP transport: %w", err)
			}
			notificationService, err := notificationapp.NewService(outbox, mailer, key, notificationapp.WorkerConfig{
				WorkerCount:  cfg.Notification.WorkerCount,
				PollInterval: cfg.Notification.PollInterval,
				SendTimeout:  cfg.Notification.SendTimeout,
			}, assembly.NotificationObserver{Runtime: telemetry})
			if err != nil {
				return nil, fmt.Errorf("configure notification services: %w", err)
			}
			preparer = notificationService
			service.Notification = notificationService
		}
		var github idapp.GitHubProvider
		if cfg.Identity.GitHubClientID != "" {
			github = idinfra.NewGitHubClient(cfg.Identity.GitHubClientID, cfg.Identity.GitHubSecret, cfg.Identity.GitHubCallback, telemetry.HTTPTransport(nil))
		}
		identityStore := idinfra.NewStore(db, cache)
		identityService, err := idapp.New(idapp.Dependencies{Tracer: telemetry.Scope("identity"), Accounts: identityStore, Sessions: identityStore, Tokens: identityStore, Flows: identityStore, Work: assembly.NewIdentityWork(db, telemetry), Passwords: idinfra.NewPasswords(), EmailPreparer: preparer, GitHub: github}, cfg.Identity.WebBaseURL, cfg.Identity.SessionIdleTTL, cfg.Identity.SessionMaxTTL)
		if err != nil {
			return nil, fmt.Errorf("configure identity services: %w", err)
		}
		organizationStore := orginfra.NewStore(db)
		organizationService, err := orgapp.New(orgapp.Dependencies{Tracer: telemetry.Scope("organization"), Work: assembly.NewOrganizationWork(db, telemetry), Queries: organizationStore, Invitations: organizationStore, Directory: identityStore, EmailPreparer: preparer}, cfg.Identity.WebBaseURL)
		if err != nil {
			return nil, fmt.Errorf("configure organization services: %w", err)
		}
		service.Identity, service.Organization = identityService, organizationService
	}
	return service, nil
}

// Start launches configured notification and attachment maintenance workers.
// Start 启动已配置的通知及附件维护 worker。
func (s *ServiceContext) Start(ctx context.Context, log *slog.Logger) error {
	if s == nil || ctx == nil {
		return errors.New("service context and run context are required")
	}
	s.workerMu.Lock()
	defer s.workerMu.Unlock()
	if s.closed {
		return errors.New("service context is closed")
	}
	if s.Notification == nil && s.Media == nil && s.Execution == nil && s.Knowledge == nil {
		return nil
	}
	if s.workerCancel != nil {
		return errors.New("service workers already started")
	}
	if log == nil {
		log = slog.Default()
	}
	workerCtx, cancel := context.WithCancel(ctx)
	s.workerCancel = cancel
	done := make(chan struct{})
	s.workerDone = done
	go func() {
		defer close(done)
		var workers sync.WaitGroup
		if s.Notification != nil {
			workers.Go(func() { s.Notification.Run(workerCtx, log) })
		}
		if s.Media != nil {
			workers.Go(func() { s.Media.RunMaintenance(workerCtx, log) })
		}
		if s.Execution != nil {
			workers.Go(func() { s.Execution.Run(workerCtx, log) })
		}
		if s.Knowledge != nil {
			workers.Go(func() { s.Knowledge.RunExtractionScan(workerCtx, log) })
		}
		workers.Wait()
	}()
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
	go func() { results <- probeResult{err: s.Cache.Ping(ctx)} }()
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
	s.closeOnce.Do(func() {
		s.workerMu.Lock()
		s.closed = true
		cancel, done := s.workerCancel, s.workerDone
		s.workerCancel = nil
		s.workerDone = nil
		s.workerMu.Unlock()
		if cancel != nil {
			cancel()
			<-done
		}
		var errs []error
		if s.mediaBytes != nil {
			errs = append(errs, s.mediaBytes.Close())
		}
		if s.SQL != nil {
			errs = append(errs, s.SQL.Close())
		}
		if s.maintenanceLease != nil {
			errs = append(errs, s.maintenanceLease.Close())
		}
		if s.Cache != nil {
			errs = append(errs, s.Cache.Close())
		}
		if s.Observability != nil {
			flush, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			errs = append(errs, s.Observability.Shutdown(flush))
			cancel()
		}
		s.closeErr = errors.Join(errs...)
	})
	return s.closeErr
}

// disabledEmail rejects email-dependent operations before any business write.
// disabledEmail 在业务写入前拒绝依赖邮件的操作。
type disabledEmail struct{}

func (disabledEmail) Prepare(context.Context, notificationcontracts.EmailCommand) (notificationcontracts.PreparedEmail, error) {
	return notificationcontracts.PreparedEmail{}, idapp.ErrUnavailable
}
