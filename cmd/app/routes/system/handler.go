// Package system implements version and dependency-backed health probe endpoints.
// Package system 实现版本与依赖健康检查端点。
package system

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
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
	group.POST("/install", installHandler(checker))
	group.GET("/jobs/:id", jobHandler)
}

// @Summary 查询系统更新状态
// @Tags system
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=v1.UpdateStatusResponse}
// @Router /api/v1/admin/updates [get]
func updateStatusHandler(checker *version.Checker) gin.HandlerFunc {
	return func(c *gin.Context) { showUpdates(c, checker.Status()) }
}

// @Summary 检查稳定版本
// @Tags system
// @Security SessionCookie
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse{data=v1.UpdateStatusResponse}
// @Router /api/v1/admin/updates/check [post]
func updateCheckHandler(checker *version.Checker) gin.HandlerFunc {
	return func(c *gin.Context) { showUpdates(c, checker.Check(c.Request.Context())) }
}

func showUpdates(c *gin.Context, status version.UpdateStatus) {
	if reply, err := version.Control(c.Request.Context(), version.Request{}); err == nil {
		status.Managed = true
		status.Jobs = reply.Jobs
	}
	common.Success(c, v1.UpdateStatusResponse{
		Current: v1.VersionResponse(status.Current), State: status.State, Checking: status.Checking,
		CheckedAt: status.CheckedAt, VerifiedAt: status.VerifiedAt, Managed: status.Managed,
		Latest: releaseResponse(status.Latest), Jobs: common.MapSlice(status.Jobs, jobResponse), Combined: status.Combined,
	})
}

func releaseResponse(v *version.Release) *v1.ReleaseResponse {
	if v == nil {
		return nil
	}
	out := &v1.ReleaseResponse{
		ManifestSHA256: v.ManifestSHA256, RollbackCompatible: v.RollbackCompatible,
		SourceBranch: v.SourceBranch, Version: v.Version, Commit: v.Commit, PublishedAt: v.PublishedAt,
		Notes: v.Notes, Platform: v.Platform, Runtime: v.Runtime, MinLauncher: v.MinLauncher,
		MinVersion: v.MinVersion, Archive: v.Archive, Size: v.Size, SHA256: v.SHA256,
	}
	if rows := v.Migrations.SQLite; rows != nil {
		out.Migrations.SQLite = make([]v1.SQLiteMigration, len(rows))
		for i, row := range rows {
			out.Migrations.SQLite[i] = v1.SQLiteMigration(row)
		}
	}
	return out
}

// @Summary 安装已验证的稳定版本
// @Tags system
// @Security SessionCookie
// @Accept json
// @Param X-CSRF-Token header string true "CSRF token"
// @Param target body v1.InstallRequest true "已验证的版本与清单摘要"
// @Success 202 {object} common.BaseResponse{data=v1.UpdateJobResponse}
// @Failure 409 {object} common.BaseResponse
// @Router /api/v1/admin/updates/install [post]
func installHandler(checker *version.Checker) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := middleware.RequirePrincipal(c)
		if !ok {
			return
		}
		var target v1.InstallRequest
		if !common.DecodeBoundedJSON(c, &target, 1024) {
			return
		}
		if !checker.Status().Matches(version.Target(target)) {
			common.Fail(c, common.NewConflict("请重新检查稳定版本", nil))
			return
		}
		reply, err := version.Control(c.Request.Context(), version.Request{Target: version.Target(target), Actor: p.UserID})
		if err != nil {
			common.Fail(c, common.NewUnavailable("无法联系升级服务，请查看任务状态", err))
			return
		}
		if reply.Conflict || len(reply.Jobs) == 0 {
			common.Fail(c, common.NewConflict("已有升级任务或当前部署不支持安装", nil))
			return
		}
		common.Response(c, 202, "accepted", jobResponse(reply.Jobs[0]))
	}
}

// @Summary 查询升级任务
// @Tags system
// @Security SessionCookie
// @Param id path string true "任务 ID"
// @Success 200 {object} common.BaseResponse{data=v1.UpdateJobResponse}
// @Router /api/v1/admin/updates/jobs/{id} [get]
func jobHandler(c *gin.Context) {
	reply, err := version.Control(c.Request.Context(), version.Request{})
	if err != nil {
		common.Fail(c, common.NewUnavailable("无法读取升级任务", err))
		return
	}
	for _, job := range reply.Jobs {
		if job.ID == c.Param("id") {
			common.Success(c, jobResponse(job))
			return
		}
	}
	common.Fail(c, common.NewNotFound("找不到该升级任务", nil))
}

func jobResponse(job version.Job) v1.UpdateJobResponse {
	return v1.UpdateJobResponse{InstallRequest: v1.InstallRequest(job.Target), ID: job.ID, Actor: job.Actor, From: job.From, Phase: job.Phase, FailedAt: job.FailedAt, Backup: job.Backup, Started: job.Started, Finished: job.Finished}
}
