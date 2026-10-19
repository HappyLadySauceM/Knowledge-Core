// Package knowledge exposes reviewable knowledge without granting model or publication authority.
// Package knowledge 暴露可审核知识，不授予模型或公开发布权限。
package knowledge

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"strconv"
)

type handler struct{ service *app.Service }

func Register(e *gin.Engine, s *app.Service, auth *identity.Service, cfg config.IdentityConfig) {
	if s == nil || auth == nil || !cfg.Enabled {
		return
	}
	h := handler{s}
	g := e.Group("/api/v1/organizations/:organization_id/knowledge", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SameOriginCSRF(cfg.WebBaseURL))
	g.GET("/domains", h.domains)
	g.POST("/domains", h.saveDomain)
	g.PATCH("/domains/:id", h.saveDomain)
	g.GET("/entries", h.entries)
	g.GET("/entries/:id", h.entry)
	g.GET("/entries/:id/versions", h.versions)
	g.POST("/entries/:id/status", h.entryStatus)
	g.POST("/entries/:id/restore", h.restoreEntry)
	g.GET("/entries/:id/feedback", h.feedbacks)
	g.POST("/entries/:id/feedback", h.feedback)
	g.GET("/skills", h.skills)
	g.POST("/skills", h.saveSkill)
	g.GET("/skills/:id", h.skill)
	g.PATCH("/skills/:id", h.saveSkill)
	g.GET("/skills/:id/versions", h.skillVersions)
	g.POST("/skills/:id/status", h.skillStatus)
	g.POST("/skills/:id/restore", h.restoreSkill)
	g.GET("/candidates", h.candidates)
	g.POST("/candidates", h.createCandidate)
	g.GET("/candidates/:id", h.candidate)
	g.PATCH("/candidates/:id", h.editCandidate)
	g.POST("/candidates/:id/approve", h.approve)
	g.POST("/candidates/:id/reject", h.reject)
	g.POST("/candidates/:id/recheck", h.recheck)
	g.GET("/extraction/configuration", h.extractionConfiguration)
	g.POST("/extraction/configuration", h.saveExtractionConfiguration)
	g.GET("/groups/:id/quiet-window", h.quietWindow)
	g.PUT("/groups/:id/quiet-window", h.saveQuietWindow)
	g.GET("/extractions", h.extractions)
	g.POST("/extractions", h.requestExtraction)
	g.GET("/extractions/:id", h.extraction)
}
func fail(c *gin.Context, e error) {
	if common.FailCommon(c, e) {
		return
	}
	switch {
	case errors.Is(e, app.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid knowledge command or source", e))
	case errors.Is(e, app.ErrForbidden):
		common.Fail(c, common.NewForbidden("knowledge or current source access denied", e))
	case errors.Is(e, app.ErrNotFound):
		common.Fail(c, common.NewNotFound("knowledge or source not found", e))
	case errors.Is(e, app.ErrConflict):
		common.Fail(c, common.NewConflict("knowledge, document or source changed; review before saving", e))
	default:
		common.Fail(c, common.NewUnavailable("knowledge service unavailable", e))
	}
}
func query(c *gin.Context) (q app.Query, ok bool) {
	p, _ := middleware.CurrentPrincipal(c)
	q = app.Query{ActorID: p.UserID, OrganizationID: c.Param("organization_id"), ID: c.Param("id"), DomainID: c.Query("domain_id"), Status: c.Query("status"), Search: c.Query("q"), Limit: 50}
	if q.ID != "" || c.Request.Method != "GET" {
		return q, true
	}
	var e error
	if v := c.Query("offset"); v != "" {
		q.Offset, e = strconv.Atoi(v)
	}
	if e == nil {
		if v := c.Query("limit"); v != "" {
			q.Limit, e = strconv.Atoi(v)
		}
	}
	if e != nil {
		fail(c, app.ErrInvalid)
		return q, false
	}
	return q, true
}
func (h handler) domains(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Domains(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeDomainResponse{}
	for _, r := range v {
		out = append(out, domain(r))
	}
	common.Success(c, out)
}
func (h handler) saveDomain(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeDomainRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.SaveDomain(c.Request.Context(), app.DomainCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, Name: b.Name, Description: b.Description, Aliases: b.Aliases, Maintainers: b.Maintainers, Policy: b.Policy, Archived: b.Archived, ExpectedVersion: b.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, domain(v))
}
func (h handler) entries(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Entries(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeEntryResponse{}
	for _, r := range v {
		out = append(out, entry(r))
	}
	common.Success(c, out)
}
func (h handler) entry(c *gin.Context) {
	q, _ := query(c)
	v, e := h.service.Entry(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, entry(v))
}
func (h handler) versions(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Versions(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeVersionResponse{}
	for _, r := range v {
		out = append(out, v1.KnowledgeVersionResponse{Version: r.Version, DocumentRevision: r.DocumentRevision, Content: content(r.Content)})
	}
	common.Success(c, out)
}
func (h handler) skills(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Skills(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeSkillResponse{}
	for _, r := range v {
		out = append(out, skill(r))
	}
	common.Success(c, out)
}
func (h handler) skill(c *gin.Context) {
	q, _ := query(c)
	v, e := h.service.Skill(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, skill(v))
}
func (h handler) saveSkill(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeSkillRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	pins := []app.Pin{}
	for _, p := range b.Knowledge {
		pins = append(pins, app.Pin{ID: p.ID, Version: p.Version})
	}
	v, e := h.service.SaveSkill(c.Request.Context(), app.SkillCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, ID: q.ID, DomainID: b.DomainID, Name: b.Name, Description: b.Description, Instruction: b.Instruction, ExpectedVersion: b.ExpectedVersion, Knowledge: pins})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, skill(v))
}
func (h handler) skillVersions(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.SkillVersions(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeSkillResponse{}
	for _, r := range v {
		out = append(out, skill(r))
	}
	common.Success(c, out)
}
func (h handler) entryStatus(c *gin.Context) { h.status(c, false) }
func (h handler) skillStatus(c *gin.Context) { h.status(c, true) }
func (h handler) status(c *gin.Context, isSkill bool) {
	q, _ := query(c)
	var b v1.KnowledgeStatusRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	r := app.StatusCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, Status: b.Status}
	if isSkill {
		v, e := h.service.SetSkillStatus(c.Request.Context(), r)
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, skill(v))
	} else {
		v, e := h.service.SetEntryStatus(c.Request.Context(), r)
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, entry(v))
	}
}
func (h handler) restoreEntry(c *gin.Context) { h.restore(c, false) }
func (h handler) restoreSkill(c *gin.Context) { h.restore(c, true) }
func (h handler) restore(c *gin.Context, isSkill bool) {
	q, _ := query(c)
	var b v1.KnowledgeRestoreRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	r := app.RestoreCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, Revision: b.Revision, ExpectedDocumentRevision: b.ExpectedDocumentRevision, ExpectedDocumentVersion: b.ExpectedDocumentVersion, ConfirmIndependentEdit: b.ConfirmIndependentEdit}
	if isSkill {
		v, e := h.service.RestoreSkill(c.Request.Context(), r)
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, skill(v))
	} else {
		v, e := h.service.RestoreEntry(c.Request.Context(), r)
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, entry(v))
	}
}
func (h handler) feedback(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeFeedbackRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.Feedback(c.Request.Context(), app.FeedbackCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, Revision: b.Revision, Helpful: b.Helpful, Reason: b.Reason, SkillID: b.SkillID})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, feedback(v))
}
func (h handler) feedbacks(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Feedbacks(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeFeedbackResponse{}
	for _, r := range v {
		out = append(out, feedback(r))
	}
	common.Success(c, out)
}
func (h handler) candidates(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Candidates(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeCandidateResponse{}
	for _, r := range v {
		out = append(out, candidate(r))
	}
	common.Success(c, out)
}
func (h handler) candidate(c *gin.Context) {
	q, _ := query(c)
	v, e := h.service.Candidate(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
func (h handler) createCandidate(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeCandidateRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.CreateCandidate(c.Request.Context(), app.CandidateCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, DomainID: b.DomainID, KnowledgeID: b.KnowledgeID, SkillID: b.SkillID, Change: b.Change, Reason: b.Reason, SkillInstruction: b.SkillInstruction, Content: contentCommand(b.Content), Sources: sourceCommands(b.Sources)})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
func (h handler) editCandidate(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeCandidateEditRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	r := app.CandidateEditCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, SkillInstruction: b.SkillInstruction}
	if b.Content != nil {
		v := contentCommand(*b.Content)
		r.Content = &v
	}
	v, e := h.service.EditCandidate(c.Request.Context(), r)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
func (h handler) approve(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeReviewRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.Approve(c.Request.Context(), app.ReviewCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, WithSkill: b.WithSkill})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
func (h handler) reject(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeRejectRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.RejectCandidate(c.Request.Context(), app.CandidateRejectCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, Reason: b.Reason})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
func (h handler) extractionConfiguration(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.ExtractionConfiguration(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, extractionConfigurationView(v))
}
func (h handler) saveExtractionConfiguration(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeExtractionConfigurationRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.ConfigureExtraction(c.Request.Context(), app.ExtractionConfigurationCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, AgentID: b.AgentID, ExpectedVersion: b.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, extractionConfigurationView(v))
}
func (h handler) quietWindow(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.QuietWindow(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, quietWindowView(v))
}
func (h handler) saveQuietWindow(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeQuietWindowRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.ConfigureQuietWindow(c.Request.Context(), app.QuietWindowCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupID: q.ID, Enabled: b.Enabled, ExpectedVersion: b.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, quietWindowView(v))
}
func (h handler) extractions(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Extractions(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := []v1.KnowledgeExtractionResponse{}
	for _, r := range v {
		out = append(out, extractionView(r))
	}
	common.Success(c, out)
}
func (h handler) requestExtraction(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeExtractionRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.RequestExtraction(c.Request.Context(), app.ExtractionCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupID: b.GroupID, Trigger: b.Trigger})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, extractionView(v))
}
func (h handler) extraction(c *gin.Context) {
	q, ok := query(c)
	if !ok {
		return
	}
	v, e := h.service.Extraction(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, extractionView(v))
}
func (h handler) recheck(c *gin.Context) {
	q, _ := query(c)
	var b v1.KnowledgeCandidateRecheckRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.RecheckCandidate(c.Request.Context(), app.CandidateRecheckCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.ID, ExpectedVersion: b.ExpectedVersion, DomainID: b.DomainID, KnowledgeID: b.KnowledgeID, SkillID: b.SkillID})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, candidate(v))
}
