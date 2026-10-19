// Package execution exposes durable human-delegated tasks and schedules.
// Package execution 暴露持久的人类委托任务与时间计划。
package execution

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"strconv"
)

type handler struct{ service *app.Service }

func Register(engine *gin.Engine, service *app.Service, auth *identity.Service, cfg config.IdentityConfig) {
	if service == nil || auth == nil || !cfg.Enabled {
		return
	}
	h := handler{service}
	g := engine.Group("/api/v1/organizations/:organization_id", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SameOriginCSRF(cfg.WebBaseURL))
	g.GET("/tasks", h.list)
	g.POST("/tasks", h.create)
	g.GET("/tasks/:id", h.get)
	g.GET("/tasks/:id/runs", h.runs)
	g.POST("/tasks/:id/retry", h.retry)
	g.GET("/task-runs/:id", h.run)
	g.POST("/task-runs/:id/cancel", h.cancel)
	g.POST("/task-runs/:id/import-attachment", h.importAttachment)
	g.GET("/schedules", h.schedules)
	g.POST("/schedules", h.createSchedule)
	g.PATCH("/schedules/:id", h.updateSchedule)
	g.GET("/schedules/:id/triggers", h.triggers)
}
func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }
func query(c *gin.Context) (q app.Query, e error) {
	q = app.Query{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), Search: c.Query("q"), Status: c.Query("status"), Limit: 50}
	if v := c.Query("offset"); v != "" {
		q.Offset, e = strconv.Atoi(v)
	}
	if e == nil {
		if v := c.Query("limit"); v != "" {
			q.Limit, e = strconv.Atoi(v)
		}
	}
	if e != nil {
		e = app.ErrInvalid
	}
	return
}
func fail(c *gin.Context, e error) {
	if common.FailCommon(c, e) {
		return
	}
	switch {
	case errors.Is(e, app.ErrInvalid), errors.Is(e, content.ErrInvalid), errors.Is(e, media.ErrInvalid), errors.Is(e, org.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid task, delegation or schedule", e))
	case errors.Is(e, app.ErrNotFound), errors.Is(e, content.ErrNotFound), errors.Is(e, media.ErrNotFound), errors.Is(e, org.ErrNotFound):
		common.Fail(c, common.NewNotFound("task or authorized resource not found", e))
	case errors.Is(e, app.ErrForbidden), errors.Is(e, content.ErrForbidden), errors.Is(e, media.ErrForbidden), errors.Is(e, agent.ErrForbidden), errors.Is(e, org.ErrForbidden):
		common.Fail(c, common.NewForbidden("task delegation or current permission denied", e))
	case errors.Is(e, app.ErrCapacity):
		common.Fail(c, common.NewConflict("execution queue or artifact budget is full", e))
	case errors.Is(e, app.ErrConflict), errors.Is(e, app.ErrLease), errors.Is(e, content.ErrConflict), errors.Is(e, media.ErrConflict):
		common.Fail(c, common.NewConflict("run, schedule or resource changed; reload before retrying", e))
	default:
		common.Fail(c, common.NewUnavailable("execution unavailable; check Agent configuration and server status", e))
	}
}
func delegation(d app.Delegation) v1.TaskDelegation {
	return v1.TaskDelegation{Kind: d.Kind, Action: d.Action, Mode: d.Mode, Targets: d.Targets, DocumentReferences: d.DocumentReferences, AssetReferences: d.AssetReferences, ReplacementAssetID: d.ReplacementAssetID, AllowPublicReplacement: d.AllowPublicReplacement}
}
func command(c *gin.Context, r v1.TaskRequest) app.TaskCommand {
	d := r.Delegation
	source := app.MessageSource{}
	if r.MessageSource != nil {
		source.GroupID = r.MessageSource.GroupID
		source.MessageID = r.MessageSource.MessageID
	}
	return app.TaskCommand{Source: source, ActorID: actor(c), OrganizationID: c.Param("organization_id"), AgentID: r.AgentID, Title: r.Title, Instruction: r.Instruction, Delegation: app.Delegation{Kind: d.Kind, Action: d.Action, Mode: d.Mode, Targets: d.Targets, DocumentReferences: d.DocumentReferences, AssetReferences: d.AssetReferences, ReplacementAssetID: d.ReplacementAssetID, AllowPublicReplacement: d.AllowPublicReplacement}}
}
func task(t app.TaskView, detail bool) v1.TaskResponse {
	out := v1.TaskResponse{ID: t.ID, OrganizationID: t.OrganizationID, InitiatorID: t.InitiatorID, AgentID: t.AgentID, Title: t.Title, Instruction: t.Instruction, Delegation: delegation(t.Delegation), CreatedAt: t.CreatedAt}
	if t.Source.GroupID != "" {
		out.MessageSource = &v1.TaskMessageSource{GroupID: t.Source.GroupID, MessageID: t.Source.MessageID}
	}
	if t.Latest != nil {
		r := run(*t.Latest, detail)
		out.Latest = &r
	}
	return out
}
func run(r app.RunView, detail bool) v1.TaskRunResponse {
	out := v1.TaskRunResponse{ID: r.ID, TaskID: r.TaskID, Status: r.Status, Number: r.Number, CreatedAt: r.CreatedAt, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, Failure: r.Failure}
	if !detail {
		return out
	}
	out.Output = r.Output
	rt := r.Snapshot.Runtime
	s := v1.TaskSnapshot{Agent: v1.RuntimeConfiguration{AgentID: rt.AgentID, ConnectionID: rt.ConnectionID, Name: rt.Name, Prompt: rt.Prompt, Model: rt.Model, AgentVersion: rt.AgentVersion, ConnectionVersion: rt.ConnectionVersion}, Documents: []v1.ArticleResponse{}, Assets: []v1.AssetResponse{}}
	s.Skills = []v1.SkillCitation{}
	if r.Snapshot.Skills != nil {
		for _, v := range r.Snapshot.Skills.Skills {
			pin := v1.SkillCitation{ID: v.ID, Name: v.Name, Revision: v.Revision, Knowledge: []v1.KnowledgeCitation{}}
			for _, k := range v.Knowledge {
				pin.Knowledge = append(pin.Knowledge, v1.KnowledgeCitation{ID: k.ID, Revision: k.Revision, DocumentID: k.DocumentID, DocumentRevision: k.DocumentRevision})
			}
			s.Skills = append(s.Skills, pin)
		}
	}
	if r.Snapshot.Message != nil {
		s.MessageSource = &v1.TaskMessageSource{GroupID: r.Snapshot.Message.Origin.GroupID, MessageID: r.Snapshot.Message.Origin.MessageID}
	}
	for _, d := range r.Snapshot.Documents {
		s.Documents = append(s.Documents, v1.ArticleResponse{ID: d.ID, OrganizationID: d.OrganizationID, OwnerID: d.OwnerID, EditorID: d.EditorID, EditorAgentID: d.EditorAgentID, Title: d.Title, Slug: d.Slug, Body: d.Body, Category: d.Category, Tags: d.Tags, Visibility: d.Visibility, Revision: d.Revision, PublishedRevision: d.PublishedRevision, Version: d.Version})
	}
	for _, a := range r.Snapshot.Assets {
		s.Assets = append(s.Assets, v1.AssetResponse{ID: a.ID, OwnerID: a.OwnerID, Name: a.Name, MIME: a.MIME, Kind: a.Kind, Visibility: a.Visibility, Digest: a.Digest, Size: a.Size, Generation: a.Generation})
	}
	out.Snapshot = &s
	for _, o := range r.Operations {
		out.Operations = append(out.Operations, v1.TaskOperation{ID: o.ID, Name: o.Name, TargetID: o.TargetID, TargetKind: o.TargetKind, Action: o.Action, Result: o.Result, Revision: o.Revision, Version: o.Version, Generation: o.Generation, CreatedAt: o.CreatedAt})
	}
	for _, a := range r.Artifacts {
		out.Artifacts = append(out.Artifacts, v1.TaskArtifact{ImportedAssetID: a.ImportedAssetID, ID: a.ID, Name: a.Name, Arguments: a.Arguments, CreatedAt: a.CreatedAt})
	}
	return out
}
func schedule(s app.ScheduleView) v1.ScheduleResponse {
	return v1.ScheduleResponse{ID: s.ID, TaskID: s.TaskID, InitiatorID: s.InitiatorID, AgentID: s.AgentID, Title: s.Title, Status: s.Status, Version: s.Version, Timing: v1.ScheduleTiming{Kind: s.Timing.Kind, Clock: s.Timing.Clock, At: s.Timing.At, Weekday: s.Timing.Weekday}, NextAt: s.NextAt, CreatedAt: s.CreatedAt}
}
func (h handler) importAttachment(c *gin.Context) {
	var request v1.TaskImportRequest
	if !common.DecodeJSON(c, &request) {
		return
	}
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	a, e := h.service.ImportAttachment(c.Request.Context(), q, request.ArtifactID)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, v1.AssetResponse{ID: a.ID, OwnerID: a.OwnerID, Name: a.Name, MIME: a.MIME, Kind: a.Kind, Visibility: a.Visibility, Digest: a.Digest, Size: a.Size, Generation: a.Generation})
}
func (h handler) list(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.List(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.TaskResponse{}
	for _, r := range rows {
		out = append(out, task(r, false))
	}
	common.Success(c, out)
}
func (h handler) create(c *gin.Context) {
	var r v1.TaskRequest
	if !common.DecodeJSON(c, &r) {
		return
	}
	v, e := h.service.Create(c.Request.Context(), command(c, r))
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, task(v, true))
}
func (h handler) get(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.Get(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, task(v, true))
}
func (h handler) runs(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Runs(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.TaskRunResponse{}
	for _, r := range rows {
		out = append(out, run(r, false))
	}
	common.Success(c, out)
}
func (h handler) run(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.GetRun(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, run(v, true))
}
func (h handler) retry(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.Retry(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, run(v, true))
}
func (h handler) cancel(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.Cancel(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, run(v, true))
}
func (h handler) schedules(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Schedules(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.ScheduleResponse{}
	for _, r := range rows {
		out = append(out, schedule(r))
	}
	common.Success(c, out)
}
func (h handler) createSchedule(c *gin.Context) {
	var r v1.ScheduleRequest
	if !common.DecodeJSON(c, &r) {
		return
	}
	v, e := h.service.CreateSchedule(c.Request.Context(), app.ScheduleCommand{Task: command(c, r.Task), Timing: app.Timing{Kind: r.Timing.Kind, Clock: r.Timing.Clock, At: r.Timing.At, Weekday: r.Timing.Weekday}})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, schedule(v))
}
func (h handler) updateSchedule(c *gin.Context) {
	var r v1.ScheduleMutationRequest
	if !common.DecodeJSON(c, &r) {
		return
	}
	v, e := h.service.UpdateSchedule(c.Request.Context(), app.ScheduleMutation{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), Action: r.Action, ExpectedVersion: r.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, schedule(v))
}
func (h handler) triggers(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.ScheduleTriggers(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.ScheduleTriggerResponse{}
	for _, r := range rows {
		out = append(out, v1.ScheduleTriggerResponse{RunID: r.RunID, Outcome: r.Outcome, Reason: r.Reason, ScheduledAt: r.ScheduledAt, ProcessedAt: r.ProcessedAt})
	}
	common.Success(c, out)
}
