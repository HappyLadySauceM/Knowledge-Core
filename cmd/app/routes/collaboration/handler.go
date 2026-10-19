// Package collaboration exposes persisted groups under current human and source authorization.
// Package collaboration 在当前人类及来源授权下暴露持久群聊。
package collaboration

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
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
	g := e.Group("/api/v1/organizations/:organization_id/groups", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SameOriginCSRF(cfg.WebBaseURL))
	g.GET("", h.list)
	g.POST("", h.save)
	g.GET("/:group_id", h.get)
	g.PATCH("/:group_id", h.save)
	g.POST("/:group_id/ownership", h.transfer)
	g.GET("/:group_id/messages", h.messages)
	g.POST("/:group_id/messages", h.send)
	g.PUT("/:group_id/read", h.read)
	g.PUT("/:group_id/resources", h.resources)
}
func fail(c *gin.Context, e error) {
	if common.FailCommon(c, e) {
		return
	}
	switch {
	case errors.Is(e, app.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid group or message", e))
	case errors.Is(e, app.ErrForbidden):
		common.Fail(c, common.NewForbidden("group access denied", e))
	case errors.Is(e, app.ErrNotFound):
		common.Fail(c, common.NewNotFound("group or source not found", e))
	case errors.Is(e, app.ErrConflict):
		common.Fail(c, common.NewConflict("group changed; reload before saving", e))
	case errors.Is(e, app.ErrUnavailable):
		common.Fail(c, common.NewUnavailable("Agent reply queue is not ready", e))
	default:
		common.Fail(c, common.NewUnavailable("group service unavailable", e))
	}
}
func query(c *gin.Context) (q app.Query, e error) {
	p, _ := middleware.CurrentPrincipal(c)
	q = app.Query{OrganizationID: c.Param("organization_id"), ActorID: p.UserID, GroupID: c.Param("group_id"), Search: c.Query("q"), Limit: 50}
	if v := c.Query("offset"); v != "" {
		q.Offset, e = strconv.Atoi(v)
	}
	if e == nil {
		if v := c.Query("limit"); v != "" {
			q.Limit, e = strconv.Atoi(v)
		}
	}
	if e == nil {
		if v := c.Query("before"); v != "" {
			q.Before, e = strconv.ParseInt(v, 10, 64)
		}
	}
	if e != nil {
		e = app.ErrInvalid
	}
	return
}
func participants(in []v1.GroupParticipant) []app.Participant {
	out := make([]app.Participant, 0, len(in))
	for _, p := range in {
		out = append(out, app.Participant{ID: p.ID, Kind: p.Kind})
	}
	return out
}
func group(v app.GroupView) v1.GroupResponse {
	out := v1.GroupResponse{ID: v.ID, OrganizationID: v.OrganizationID, OwnerID: v.OwnerID, Name: v.Name, Avatar: v.Avatar, Announcement: v.Announcement, Version: v.Version, LastSequence: v.LastSequence, ReadSequence: v.ReadSequence, Participants: []v1.GroupParticipant{}}
	out.References = []v1.MessageReference{}
	for _, r := range v.References {
		out.References = append(out.References, v1.MessageReference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
	}
	for _, p := range v.Participants {
		out.Participants = append(out.Participants, v1.GroupParticipant{ID: p.ID, Kind: p.Kind})
	}
	return out
}
func message(v app.MessageView) v1.GroupMessageResponse {
	out := v1.GroupMessageResponse{ID: v.ID, GroupID: v.GroupID, AuthorID: v.AuthorID, AuthorKind: v.AuthorKind, Body: v.Body, ReplyToID: v.ReplyToID, RunID: v.RunID, ReplyRunIDs: append([]string(nil), v.ReplyRunIDs...), Sequence: v.Sequence, CreatedAt: v.CreatedAt.Unix(), References: []v1.MessageReference{}, Mentions: []v1.GroupParticipant{}}
	for _, r := range v.References {
		out.References = append(out.References, v1.MessageReference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
	}
	for _, p := range v.Mentions {
		out.Mentions = append(out.Mentions, v1.GroupParticipant{ID: p.ID, Kind: p.Kind})
	}
	return out
}
func (h handler) list(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Groups(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := make([]v1.GroupResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, group(v))
	}
	common.Success(c, out)
}
func (h handler) get(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	v, e := h.service.Group(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, group(v))
}
func (h handler) save(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	var b v1.GroupRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.SaveGroup(c.Request.Context(), app.GroupCommand{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: q.GroupID, Name: b.Name, Avatar: b.Avatar, Announcement: b.Announcement, Participants: participants(b.Participants), ExpectedVersion: b.ExpectedVersion})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, group(v))
}
func (h handler) transfer(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	var b v1.GroupOwnershipRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	v, e := h.service.TransferOwnership(c.Request.Context(), q, b.ExpectedVersion, b.UserID)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, group(v))
}
func (h handler) messages(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	rows, e := h.service.Messages(c.Request.Context(), q)
	if e != nil {
		fail(c, e)
		return
	}
	out := make([]v1.GroupMessageResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, message(v))
	}
	common.Success(c, out)
}
func (h handler) send(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	var b v1.MessageRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	refs := make([]app.Reference, 0, len(b.References))
	for _, r := range b.References {
		refs = append(refs, app.Reference{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
	}
	v, e := h.service.Send(c.Request.Context(), app.MessageCommand{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupID: q.GroupID, Body: b.Body, ReplyToID: b.ReplyToID, ClientKey: b.ClientKey, References: refs, Mentions: participants(b.Mentions)})
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, message(v))
}
func (h handler) read(c *gin.Context) {
	q, e := query(c)
	if e != nil {
		fail(c, e)
		return
	}
	var b v1.ReadCursorRequest
	if !common.DecodeJSON(c, &b) {
		return
	}
	if e = h.service.MarkRead(c.Request.Context(), q, b.Sequence); e != nil {
		fail(c, e)
		return
	}
	common.Success(c, nil)
}
