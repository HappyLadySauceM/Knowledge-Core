// Package agent exposes human-authorized model connections and independent Agent configurations.
// Package agent 暴露人类授权的模型连接和独立 Agent 配置。
package agent

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"strconv"
)

type handler struct{ service *application.Service }

func Register(engine *gin.Engine, service *application.Service, auth *identity.Service, cfg config.IdentityConfig) {
	if service == nil || auth == nil || !cfg.Enabled {
		return
	}
	h := handler{service}
	g := engine.Group("/api/v1/organizations/:organization_id", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SameOriginCSRF(cfg.WebBaseURL))
	g.GET("/model-connections", h.connections)
	g.POST("/model-connections", h.saveConnection)
	g.PATCH("/model-connections/:id", h.saveConnection)
	g.DELETE("/model-connections/:id", h.removeConnection)
	g.POST("/model-connections/:id/check", h.probe)
	g.GET("/agents", h.agents)
	g.POST("/agents", h.saveAgent)
	g.PATCH("/agents/:id", h.saveAgent)
}
func fail(c *gin.Context, e error) {
	if common.FailCommon(c, e) {
		return
	}
	switch {
	case errors.Is(e, application.ErrInvalid), errors.Is(e, application.ErrBudget), errors.Is(e, org.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid agent configuration or model response", e))
	case errors.Is(e, application.ErrForbidden), errors.Is(e, org.ErrForbidden):
		common.Fail(c, common.NewForbidden("agent configuration access denied", e))
	case errors.Is(e, application.ErrNotFound), errors.Is(e, org.ErrNotFound):
		common.Fail(c, common.NewNotFound("agent configuration not found", e))
	case errors.Is(e, application.ErrConflict):
		common.Fail(c, common.NewConflict("agent configuration changed; reload before saving", e))
	case errors.Is(e, application.ErrReferenced):
		common.Fail(c, common.NewConflict("connection or model is used by an Agent", e))
	default:
		common.Fail(c, common.NewUnavailable("model unavailable; check server key, endpoint policy and provider configuration", e))
	}
}
func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }
func query(c *gin.Context) (application.Query, error) {
	q := application.Query{ActorID: actor(c), OrganizationID: c.Param("organization_id"), Limit: 50}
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
		return q, application.ErrInvalid
	}
	return q, nil
}
func connection(v application.ConnectionView) v1.ModelConnectionResponse {
	return v1.ModelConnectionResponse{ID: v.ID, Name: v.Name, Protocol: v.Protocol, BaseURL: v.BaseURL, Models: v.Models, KeyConfigured: v.KeyConfigured, Version: v.Version}
}
func agent(v application.AgentView) v1.AgentResponse {
	return v1.AgentResponse{SkillIDs: v.SkillIDs, ID: v.ID, Name: v.Name, Duty: v.Duty, Prompt: v.Prompt, ConnectionID: v.ConnectionID, Model: v.Model, Enabled: v.Enabled, Version: v.Version}
}
func (h handler) connections(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Connections(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := make([]v1.ModelConnectionResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, connection(r))
	}
	common.Success(c, out)
}
func (h handler) agents(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Agents(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := make([]v1.AgentResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, agent(r))
	}
	common.Success(c, out)
}
func (h handler) saveConnection(c *gin.Context) {
	var in v1.ModelConnectionRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, e := h.service.SaveConnection(c.Request.Context(), application.ConnectionCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), Name: in.Name, Protocol: in.Protocol, BaseURL: in.BaseURL, APIKey: in.APIKey, Models: in.Models, ExpectedVersion: in.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, connection(v))
}
func (h handler) removeConnection(c *gin.Context) {
	var in struct {
		ExpectedVersion int64 `json:"expected_version" binding:"required,min=1"`
	}
	if !common.DecodeJSON(c, &in) {
		return
	}
	if e := h.service.RemoveConnection(c.Request.Context(), application.ConnectionCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), ExpectedVersion: in.ExpectedVersion}); e != nil {
		fail(c, e)
		return
	}
	common.Success(c, gin.H{"deleted": true})
}
func (h handler) saveAgent(c *gin.Context) {
	var in v1.AgentRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, e := h.service.SaveAgent(c.Request.Context(), application.AgentCommand{SkillIDs: in.SkillIDs, ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), Name: in.Name, Duty: in.Duty, Prompt: in.Prompt, ConnectionID: in.ConnectionID, Model: in.Model, Enabled: in.Enabled, ExpectedVersion: in.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, agent(v))
}
func (h handler) probe(c *gin.Context) {
	var in v1.ModelProbeRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	text, e := h.service.Probe(c.Request.Context(), application.ConnectionCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id")}, in.Model)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, v1.ModelProbeResponse{Message: text})
}
