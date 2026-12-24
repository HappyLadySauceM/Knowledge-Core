// Package app builds the executable command and manages one graceful API lifecycle.
// Package app 构建可执行命令并管理 API 服务的完整生命周期。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/router"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
)

// NewRootCommand constructs the CLI without relying on process-wide mutable state.
// NewRootCommand 构建 CLI 时不依赖进程级可变状态。
//
// It takes no arguments and returns an independently configured Cobra command. Execute it with the process signal context.
// 无需参数，返回独立的 Cobra 命令；执行时传入进程信号上下文。
//
// Example:
//
//	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
//	defer stop()
//	return app.NewRootCommand().ExecuteContext(ctx)
//
// 示例：
//
//	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
//	defer stop()
//	return app.NewRootCommand().ExecuteContext(ctx)
func NewRootCommand() *cobra.Command {
	appOptions := appoptions.NewOptions()
	cmd := &cobra.Command{
		Use:           "knowledge-core",
		Short:         "Start the KnowledgeCore API server",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, settings, err := appOptions.Load(cmd)
			if err != nil {
				return err
			}
			ginMode := gin.ReleaseMode
			if strings.EqualFold(cfg.Logging.Level, "debug") {
				ginMode = gin.DebugMode
			}
			// Gin's mode is process-wide and not safe to mutate at runtime:
			// it stays fixed at the startup level while the slog level reloads.
			// gin 的模式是进程级且不便于运行时修改：它保持启动时的级别，
			// 而 slog 级别可以热更新。
			gin.SetMode(ginMode)
			log, levels, err := logging.New(cfg.Logging.Level, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			return run(cmd.Context(), runtime{config: cfg, settings: settings, path: appOptions.ConfigPath, log: log, levels: levels})
		},
	}
	appOptions.AddFlags(cmd)
	cmd.AddCommand(newInitializeCommand(), newBackupCommand(), newRestoreCommand(), newLauncherCommand())
	return cmd
}

// runtime groups the startup configuration with everything needed to watch it.
// runtime 将启动配置与监听它所需的全部部件聚合在一起。
type runtime struct {
	config   config.Config
	settings *viper.Viper
	path     string
	log      *slog.Logger
	levels   *slog.LevelVar
}

// run creates dependencies, serves HTTP, and drains requests before closing pools.
// run 创建依赖、提供 HTTP 服务，并在关闭连接池前等待请求结束。
func run(ctx context.Context, rt runtime) (runErr error) {
	cfg := rt.config
	log := rt.log
	startupCtx, cancelStartup := context.WithTimeout(ctx, cfg.Server.StartupTimeout)
	defer cancelStartup()
	observability.InstallDiagnostics(log)
	service, err := svc.NewServiceContext(startupCtx, cfg)
	if err != nil {
		return err
	}
	defer func() {
		if err := service.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close service dependencies: %w", err))
		}
	}()
	log = logging.Correlate(log, service.Observability.Logs)
	rt.log = log
	dir := os.Getenv("KNOWLEDGE_CORE_CANDIDATE")
	candidate := dir != "" && dir != "0"
	if candidate && !checkSchema(startupCtx, service.SQL, dir) {
		return errors.New("candidate migration history mismatch")
	}
	if cfg.Identity.Enabled && !candidate {
		created, err := service.Identity.EnsureDefaultOwner(startupCtx)
		if err != nil {
			return fmt.Errorf("initialize default owner: %w", err)
		}
		if created {
			log.InfoContext(ctx, "Default owner and organization initialized; password change required at first login")
		}
	}
	cancelStartup()
	if !candidate {
		if err := service.Start(ctx, log); err != nil {
			return fmt.Errorf("start service workers: %w", err)
		}
	}

	// Routes and middleware consume the startup configuration; only whitelisted
	// keys are applied live through the provider's subscriptions.
	// 路由与中间件消费启动配置；只有白名单键会通过 Provider 的订阅实时生效。
	routes, err := router.New(cfg, log, service)
	if err != nil {
		return fmt.Errorf("configure HTTP routes: %w", err)
	}
	if routes.Updates != nil && !candidate {
		stopUpdates := routes.Updates.Start(ctx)
		defer stopUpdates()
	}
	stopWatching := rt.watchConfiguration(ctx)
	defer stopWatching()
	address := net.JoinHostPort(cfg.Server.Address, strconv.Itoa(cfg.Server.Port))
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on configured HTTP address: %w", err)
	}
	server := &http.Server{
		Addr:              address,
		Handler:           routes.Engine,
		ReadHeaderTimeout: cfg.Server.ReadHeaderTimeout,
		ReadTimeout:       cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
		MaxHeaderBytes:    1 << 20,
	}
	serveErrors := make(chan error, 1)
	routes.SetReady(true)
	log.InfoContext(ctx, "HTTP server listening", "address", address)
	go func() { serveErrors <- server.Serve(listener) }()

	// The launcher opens the worker gate only after persisting a verified version.
	// 启动器仅在验证成功并持久化版本后才允许后台任务运行。
	if candidate {
		var gate [1]byte
		stopRead := context.AfterFunc(ctx, func() { os.Stdin.Close() })
		_, err := os.Stdin.Read(gate[:])
		stopRead()
		if err != nil || gate[0] != 1 {
			server.Close()
			return errors.New("upgrade activation cancelled")
		}
		if err := service.Start(ctx, log); err != nil {
			server.Close()
			return err
		}
		if routes.Updates != nil {
			defer routes.Updates.Start(ctx)()
		}
	}
	select {
	case <-ctx.Done():
		routes.SetReady(false)
		shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
		defer cancelShutdown()
		if err := server.Shutdown(shutdownCtx); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("shut down HTTP server: %w", err), server.Close())
		}
		if err := <-serveErrors; err != nil && !errors.Is(err, http.ErrServerClosed) {
			runErr = errors.Join(runErr, fmt.Errorf("serve HTTP requests: %w", err))
		}
		log.Info("HTTP server stopped")
	case err := <-serveErrors:
		routes.SetReady(false)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			runErr = fmt.Errorf("serve HTTP requests: %w", err)
		}
	}
	return runErr
}

// watchConfiguration starts the dynamic configuration source and returns a stop
// function that safely ends watching, even on repeated calls, and waits for the
// source to close. Unexpected exits are reported immediately. Watching is
// optional: failures are logged and the process keeps serving with the last
// validated configuration instead of exiting.
// watchConfiguration 启动动态配置源并返回可重复调用的停止函数，结束监听并等待源关闭。
// 监听意外退出时立即报告。
// 监听是可选的：失败时只记录日志，进程会继续使用最后一次校验通过的配置提供服务，
// 而不是退出。
func (rt runtime) watchConfiguration(ctx context.Context) (stop func()) {
	provider := config.NewProvider(rt.config, rt.log)
	provider.OnChange(func(old, next config.Config) {
		if old.Logging.Level == next.Logging.Level {
			return
		}
		if err := logging.SetLevel(rt.levels, next.Logging.Level); err != nil {
			rt.log.Warn("rejected logging level change", "level", next.Logging.Level, "error", err)
			return
		}
		rt.log.Info("logging level updated", "level", next.Logging.Level)
	})

	source, err := config.NewFileSource(rt.settings, rt.path, rt.log)
	if err != nil {
		rt.log.Warn("configuration watching disabled; startup configuration stays in effect", "error", err)
		return func() {}
	}
	watchCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := provider.Run(watchCtx, source); err != nil {
			// Degrade instead of failing: the last known configuration stays active.
			// 降级而非失败：继续使用最后一次已知的配置。
			rt.log.Warn("configuration watching stopped; keeping last known configuration", "error", err)
		}
	}()
	var stopOnce sync.Once
	return func() {
		stopOnce.Do(cancel)
		<-done
	}
}
