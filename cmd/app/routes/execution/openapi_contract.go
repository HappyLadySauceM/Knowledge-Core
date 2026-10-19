package execution

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse
var _ v1.TaskRequest

// tasksContract documents permission-filtered durable tasks, not browser simulations.
// tasksContract 声明经过权限过滤的持久任务，不是浏览器模拟。
// @Summary 分页读取任务
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param q query string false "Title search"
// @Param status query string false "Latest run status"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.TaskResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/tasks [get]
func tasksContract() {}

// createTaskContract admits one immutable human delegation and a new run atomically.
// createTaskContract 原子接纳不可变人类委托及一次新执行。
// @Summary 创建明确目标与动作的任务
// @Tags execution
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.TaskRequest true "Explicit delegation"
// @Success 200 {object} common.BaseResponse{data=v1.TaskResponse}
// @Failure 400,401,403,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/tasks [post]
func createTaskContract() {}

// taskContract rechecks current source permissions before returning snapshots.
// taskContract 返回快照前复核当前来源权限。
// @Summary 任务详情及最新执行工作区
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Task"
// @Success 200 {object} common.BaseResponse{data=v1.TaskResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/tasks/{id} [get]
func taskContract() {}

// runsContract lists bounded historical attempts without their large snapshot bodies.
// runsContract 分页列出历史执行，不返回大型快照正文。
// @Summary 分页读取执行历史摘要
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Task"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.TaskRunResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/tasks/{id}/runs [get]
func runsContract() {}

// retryContract preserves the original human and captures new fixed resource versions.
// retryContract 保留原始人类身份并固定新的资源版本。
// @Summary 人工重试（创建新 run）
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Task"
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse{data=v1.TaskRunResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/tasks/{id}/retry [post]
func retryContract() {}

// runContract includes fixed versions, committed operations and unapplied generated artifacts.
// runContract 返回固定版本、已提交操作及未应用生成产物。
// @Summary 执行详情与产物
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Run"
// @Success 200 {object} common.BaseResponse{data=v1.TaskRunResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/task-runs/{id} [get]
func runContract() {}

// cancelContract fences late workers without falsely reverting committed operations.
// cancelContract 拦截迟到 worker，不伪称回滚已提交操作。
// @Summary 取消执行（保留已提交结果）
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Run"
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse{data=v1.TaskRunResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/task-runs/{id}/cancel [post]
func cancelContract() {}

// importAttachmentContract registers a generated text artifact once after explicit human confirmation.
// importAttachmentContract 在人类明确确认后仅登记一次生成的文本产物。
// @Summary 明确导入生成附件
// @Tags execution
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Run"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.TaskImportRequest true "Generated artifact"
// @Success 200 {object} common.BaseResponse{data=v1.AssetResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/task-runs/{id}/import-attachment [post]
func importAttachmentContract() {}

// schedulesContract exposes actual persistent Asia/Shanghai plans.
// schedulesContract 暴露真实持久的 Asia/Shanghai 计划。
// @Summary 分页读取时间计划
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.ScheduleResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/schedules [get]
func schedulesContract() {}

// createScheduleContract supports once, daily and weekly without creating an immediate run.
// createScheduleContract 支持一次、每日、每周计划，不立即创建执行。
// @Summary 创建时间计划
// @Tags execution
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.ScheduleRequest true "Delegation and timing"
// @Success 200 {object} common.BaseResponse{data=v1.ScheduleResponse}
// @Failure 400,401,403,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/schedules [post]
func createScheduleContract() {}

// updateScheduleContract uses version CAS and never cancels an already admitted run.
// updateScheduleContract 使用版本 CAS，且不取消已接纳的执行。
// @Summary 暂停或恢复计划
// @Tags execution
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Schedule"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.ScheduleMutationRequest true "Action and expected version"
// @Success 200 {object} common.BaseResponse{data=v1.ScheduleResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/schedules/{id} [patch]
func updateScheduleContract() {}

// triggersContract records one actual due point, including skipped or blocked outcomes.
// triggersContract 记录实际到期点，包括跳过或阻止结果。
// @Summary 分页读取计划触发历史
// @Tags execution
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Schedule"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.ScheduleTriggerResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/schedules/{id}/triggers [get]
func triggersContract() {}
