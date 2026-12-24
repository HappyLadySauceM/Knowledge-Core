// Package router builds one dependency-injected Gin engine for the API process.
// Package router 为 API 进程构建一个依赖注入的 Gin 引擎。
package router

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/routes/agent"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/routes/content"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/routes/media"
	"log/slog"
	"net/http"
	"os"
	"sync/atomic"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "github.com/HappyLadySauceM/Knowledge-Core/api/swagger/docs"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/routes/system"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/routes/user"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/svc"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

// ServerRouter owns one HTTP engine and its readiness state.
// ServerRouter 管理单个 HTTP 引擎及其就绪状态。
type ServerRouter struct {
	Engine  *gin.Engine
	Updates *version.Checker
	read    atomic.Bool
}

// New constructs routes and security middleware without global router mutation.
// New 构建路由与安全中间件，不修改全局路由状态。
//
// Parameters are validated runtime settings, a logger, and initialized shared services. Returns the configured engine or a proxy-validation error.
// 参数为已校验的运行配置、日志记录器和已初始化的共享服务；成功时返回引擎，无效代理设置时返回错误。
//
// Example:
//
//	httpRoutes, err := router.New(cfg, log, service)
//	if err != nil {
//		return err
//	}
//	http.ListenAndServe(address, httpRoutes.Engine)
//
// 示例：
//
//	httpRoutes, err := router.New(cfg, log, service)
//	if err != nil {
//		return err
//	}
//	http.ListenAndServe(address, httpRoutes.Engine)
func New(cfg config.Config, log *slog.Logger, service *svc.ServiceContext) (*ServerRouter, error) {
	if log == nil || service == nil {
		return nil, errors.New("logger and service context are required")
	}
	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	engine.MaxMultipartMemory = 1 << 20
	engine.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if os.Getenv("KNOWLEDGE_CORE_COMBINED") == "1" {
		cfg.Server.TrustedProxies = append(cfg.Server.TrustedProxies, "127.0.0.1")
	}
	if len(cfg.Server.TrustedProxies) == 0 {
		if err := engine.SetTrustedProxies(nil); err != nil {
			return nil, errors.New("disable trusted proxy headers")
		}
	} else if err := engine.SetTrustedProxies(cfg.Server.TrustedProxies); err != nil {
		return nil, errors.New("configure trusted proxy addresses")
	}

	r := &ServerRouter{Engine: engine}
	engine.Use(
		middleware.SecurityHeaders(cfg.Server.TrustedProxies),
		middleware.RequestID(),
		middleware.ObserveHTTP(service.Observability),
		middleware.AccessLog(log),
		errorLog(log),
		middleware.Recover(log),
		middleware.RequestTimeout(cfg.Server.RequestTimeout, middleware.UploadPolicy{MaxBytes: cfg.Media.MaxFileBytes, Timeout: cfg.Media.UploadTimeout}),
		middleware.LimitRequestBody(cfg.Server.MaxBodyBytes, middleware.UploadPolicy{MaxBytes: cfg.Media.MaxFileBytes, Timeout: cfg.Media.UploadTimeout}),
		middleware.LimitConcurrency(cfg.Server.MaxConcurrentRequests),
	)
	system.Register(engine, service, &r.read, cfg.Server.HealthCheckTimeout)
	content.Register(engine, service.Content, service.Identity, cfg.Identity, service.Organization, middleware.NewIdentityLimiter(service.Cache, service.Identity), service.Media)
	media.Register(engine, service.Media, service.Identity, cfg.Identity, service.Organization)
	if cfg.Identity.Enabled {
		limiter := middleware.NewIdentityLimiter(service.Cache, service.Identity)
		r.Updates = version.NewChecker()
		admin := engine.Group("/api/v1/admin/updates", middleware.NoStore(), middleware.IdentityAuth(service.Identity), middleware.SiteOwner(service.Organization), middleware.SameOriginCSRF(cfg.Identity.WebBaseURL))
		system.RegisterUpdates(admin, r.Updates)
		user.Register(engine, service.Identity, limiter, cfg.Identity, service.Organization, service.Content)
		agent.Services{AI: service.AI, MCP: service.MCP, Content: service.Content, Media: service.Media}.Register(engine, cfg.Identity.WebBaseURL, service.Organization, limiter)
	}
	engine.NoRoute(func(c *gin.Context) {
		common.Fail(c, common.NewNotFound("route not found", nil))
	})
	engine.NoMethod(func(c *gin.Context) {
		common.Fail(c, common.NewMethodNotAllowed("method not allowed", nil))
	})
	if cfg.Swagger.Enabled {
		engine.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}
	return r, nil
}

// SetReady controls readiness independently of process liveness.
// SetReady 独立于进程存活状态设置服务就绪标志。
//
// Pass false before draining and true only after all dependencies and the listener are available.
// 服务关闭和等待排空请求前传入 false；依赖就绪且监听器启动后才传入 true。
func (r *ServerRouter) SetReady(ready bool) {
	if r != nil {
		r.read.Store(ready)
	}
}

// errorLog records only safe HTTP errors and never serializes their wrapped causes.
// errorLog 仅记录安全 HTTP 错误，不序列化错误附带的内部原因。
func errorLog(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		if len(c.Errors) == 0 && c.Writer.Status() < http.StatusInternalServerError {
			return
		}
		log.ErrorContext(c.Request.Context(), "HTTP request failed",
			"status", c.Writer.Status(),
			"message", common.ErrorMessage(firstError(c.Errors)),
		)
	}
}

// firstError returns the first logged Gin error or nil for an otherwise unhandled 500.
// firstError 返回首个 Gin 错误；未处理的 500 响应返回 nil。
func firstError(errs []*gin.Error) error {
	if len(errs) == 0 {
		return nil
	}
	return errs[0]
}
