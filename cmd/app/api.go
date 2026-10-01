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
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/spf13/cobra"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/router"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/logging"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/options"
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
	var overrides *appoptions.Overrides
	cmd := &cobra.Command{
		Use:           "knowledge-core",
		Short:         "Start the Knowledge-Core API server",
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("config") && strings.TrimSpace(overrides.ConfigPath) == "" {
				return errors.New("explicit configuration path cannot be empty")
			}
			cfg, err := config.Load(overrides.ConfigPath)
			if err != nil {
				return err
			}
			overrides.Apply(cmd, &cfg)
			if err := cfg.Validate(); err != nil {
				return fmt.Errorf("validate configuration: %w", err)
			}
			ginMode := gin.ReleaseMode
			if strings.EqualFold(cfg.Logging.Level, "debug") {
				ginMode = gin.DebugMode
			}
			gin.SetMode(ginMode)
			log, err := logging.New(cfg.Logging.Level, cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			return run(cmd.Context(), cfg, log)
		},
	}
	overrides = appoptions.AddFlags(cmd)
	return cmd
}

// run creates dependencies, serves HTTP, and drains requests before closing pools.
// run 创建依赖、提供 HTTP 服务，并在关闭连接池前等待请求结束。
func run(ctx context.Context, cfg options.Config, log *slog.Logger) (runErr error) {
	startupCtx, cancelStartup := context.WithTimeout(ctx, cfg.Server.StartupTimeout)
	service, err := svc.NewServiceContext(startupCtx, cfg)
	cancelStartup()
	if err != nil {
		return err
	}
	defer func() {
		if err := service.Close(); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("close service dependencies: %w", err))
		}
	}()

	routes, err := router.New(cfg, log, service)
	if err != nil {
		return fmt.Errorf("configure HTTP routes: %w", err)
	}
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
