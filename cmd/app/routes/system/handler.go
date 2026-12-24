// Package system implements version and dependency-backed health probe endpoints.
// Package system 实现版本与依赖健康检查端点。
package system

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/version"
)

// ReadinessChecker verifies all external dependencies required to serve requests.
// ReadinessChecker 检查处理请求所需的所有外部依赖。
type ReadinessChecker interface {
	CheckReady(context.Context) error
}

// Register installs stable version and live/readiness probe routes.
// Register 注册稳定的版本信息、存活探针与就绪探针。
//
// Parameters are the Gin engine, dependency checker, shared readiness flag, and total per-probe timeout.
// Invalid dependencies and failed readiness checks receive the standard HTTP 503 envelope.
// 参数为 Gin 引擎、依赖检查器、共享就绪标志和每次探针的总超时；依赖无效或检查失败时返回统一的 HTTP 503。
//
// Example:
//
//	system.Register(engine, service, &ready, time.Second)
//
// 示例：
//
//	system.Register(engine, service, &ready, time.Second)
func Register(engine *gin.Engine, checker ReadinessChecker, ready *atomic.Bool, timeout time.Duration) {
	engine.GET("/livez", liveHandler)
	engine.GET("/readyz", readinessHandler(checker, ready, timeout))
	engine.GET("/api/v1/version", versionHandler)
}

// liveHandler reports process liveness without contacting external dependencies.
// liveHandler 在不连接外部依赖的情况下返回进程存活状态。
//
// @Summary     Probe process liveness
// @Summary     检查进程存活状态
// @Description This probe reports whether the HTTP process can handle requests.
// @Description 此探针报告 HTTP 进程是否可以处理请求。
// @Tags        system
// @Produce     json
// @Success     200 {object} common.BaseResponse{data=v1.HealthResponse}
// @Router      /livez [get]
func liveHandler(c *gin.Context) {
	common.Success(c, v1.HealthResponse{Status: "alive"})
}

// readinessHandler constructs a bounded probe that checks the configured database and temporary-state backend.
// readinessHandler 构造一个有界探针，用于检查配置的数据库与临时状态后端。
//
// @Summary     Probe dependency readiness
// @Summary     检查依赖就绪状态
// @Description This probe checks the configured database and temporary-state backend within one shared timeout.
// @Description 此探针在统一超时期限内检查配置的数据库与临时状态后端。
// @Tags        system
// @Produce     json
// @Success     200 {object} common.BaseResponse{data=v1.HealthResponse}
// @Failure     503 {object} common.BaseResponse
// @Router      /readyz [get]
func readinessHandler(checker ReadinessChecker, ready *atomic.Bool, timeout time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		if ready == nil || !ready.Load() || checker == nil {
			common.Fail(c, common.NewUnavailable("service is not ready", nil))
			return
		}
		ctx, cancel := context.WithTimeout(c.Request.Context(), timeout)
		defer cancel()
		if err := checker.CheckReady(ctx); err != nil {
			common.Fail(c, common.NewUnavailable("dependencies are unavailable", err))
			return
		}
		common.Success(c, v1.HealthResponse{Status: "ready"})
	}
}

// versionHandler returns static build metadata with the shared API response envelope.
// versionHandler 使用统一的 API 外层结构返回静态构建信息。
//
// @Summary     Get build information
// @Summary     获取构建信息
// @Description Returns public version metadata and does not expose runtime configuration.
// @Description 返回公开版本信息，不暴露运行时配置。
// @Tags        system
// @Produce     json
// @Success     200 {object} common.BaseResponse{data=v1.VersionResponse}
// @Router      /api/v1/version [get]
func versionHandler(c *gin.Context) {
	info := version.Current()
	common.Success(c, v1.VersionResponse{
		Name: info.Name, Version: info.Version, Commit: info.Commit, BuildDate: info.BuildDate, GoVersion: info.GoVersion,
	})
}

// RegisterUpdates exposes release checks to the authenticated site owner.
// RegisterUpdates 为通过认证的站主注册版本检查接口。
func RegisterUpdates(group *gin.RouterGroup, checker *version.Checker) {
	group.GET("", updateStatusHandler(checker))
	group.POST("/check", updateCheckHandler(checker))
}

// @Summary 查询系统更新状态
// @Tags system
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=version.UpdateStatus}
// @Router /api/v1/admin/updates [get]
func updateStatusHandler(checker *version.Checker) gin.HandlerFunc {
	return func(c *gin.Context) { common.Success(c, checker.Status()) }
}

// @Summary 检查稳定版本
// @Tags system
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse{data=version.UpdateStatus}
// @Router /api/v1/admin/updates/check [post]
func updateCheckHandler(checker *version.Checker) gin.HandlerFunc {
	return func(c *gin.Context) { common.Success(c, checker.Check(c.Request.Context())) }
}
