// Package content adapts authorized blog use cases to HTTP.
// Package content 将经过授权的博客用例适配到 HTTP。
package content

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"strconv"
)

type handler struct{ service *application.Service }

// Register shares the same services with public readers and authenticated editors.
// Register 为公开读者与经过认证的编辑者接入同一组服务。
func Register(engine *gin.Engine, service *application.Service, auth *identity.Service, cfg config.IdentityConfig) {
	if service == nil {
		return
	}
	h := handler{service}
	public := engine.Group("/api/v1/blog")
	public.GET("/articles", h.published)
	public.GET("/articles/:slug", h.publishedOne)
	public.GET("/site", h.site)
	if !cfg.Enabled || auth == nil {
		return
	}
	private := engine.Group("/api/v1/organizations/:organization_id", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SameOriginCSRF(cfg.WebBaseURL))
	private.GET("/articles", h.list)
	private.POST("/articles", h.create)
	private.GET("/articles/:id", h.get)
	private.PATCH("/articles/:id", h.revise)
	private.DELETE("/articles/:id", h.remove)
	private.POST("/articles/:id/publish", h.publish)
	private.POST("/articles/:id/unpublish", h.unpublish)
	private.GET("/articles/:id/revisions", h.revisions)
	private.GET("/articles/:id/proposals", h.proposals)
	private.POST("/articles/:id/proposals", h.propose)
	private.POST("/articles/:id/proposals/:proposal_id/accept", h.accept)
	private.POST("/articles/:id/proposals/:proposal_id/reject", h.reject)
	private.PUT("/site", h.saveSite)
}
func fail(c *gin.Context, err error) {
	if common.FailCommon(c, err) {
		return
	}
	switch {
	case errors.Is(err, media.ErrInvalid), errors.Is(err, application.ErrInvalid), errors.Is(err, organization.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid article request", err))
	case errors.Is(err, application.ErrConflict), errors.Is(err, organization.ErrConflict):
		common.Fail(c, common.NewConflict("article or proposal conflicts with the current revision", err))
	case errors.Is(err, media.ErrForbidden), errors.Is(err, application.ErrForbidden), errors.Is(err, organization.ErrForbidden):
		common.Fail(c, common.NewForbidden("resource access denied", err))
	case errors.Is(err, media.ErrNotFound), errors.Is(err, application.ErrNotFound), errors.Is(err, organization.ErrNotFound):
		common.Fail(c, common.NewNotFound("resource not found", err))
	default:
		common.Fail(c, common.NewUnavailable("blog service is temporarily unavailable", err))
	}
}
func article(v application.ArticleView) v1.ArticleResponse {
	return v1.ArticleResponse{ID: v.ID, OrganizationID: v.OrganizationID, OwnerID: v.OwnerID, EditorID: v.EditorID, EditorAgentID: v.EditorAgentID, Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: v.Tags, Visibility: v.Visibility, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}
}
func articles(rows []application.ArticleView) []v1.ArticleResponse {
	out := make([]v1.ArticleResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, article(v))
	}
	return out
}
func proposal(v application.ProposalView) v1.ProposalResponse {
	return v1.ProposalResponse{ID: v.ID, ArticleID: v.ArticleID, AuthorID: v.AuthorID, AgentID: v.AgentID, Title: v.Title, Body: v.Body, Category: v.Category, Tags: v.Tags, BaseRevision: v.BaseRevision, Status: v.Status, ReviewedBy: v.ReviewedBy, ReviewedAt: v.ReviewedAt, RejectionReason: v.RejectionReason}
}
func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }
func query(c *gin.Context) application.ArticleQuery {
	return application.ArticleQuery{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id")}
}
func paging(c *gin.Context) (int, int, bool) {
	offset, limit := 0, 50
	var err error
	if c.Query("offset") != "" {
		offset, err = strconv.Atoi(c.Query("offset"))
		if err != nil {
			return 0, 0, false
		}
	}
	if c.Query("limit") != "" {
		limit, err = strconv.Atoi(c.Query("limit"))
		if err != nil {
			return 0, 0, false
		}
	}
	return offset, limit, offset >= 0 && limit >= 1 && limit <= 100
}
func (h handler) published(c *gin.Context) {
	offset, limit, ok := paging(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	rows, err := h.service.Published(c.Request.Context(), c.Query("q"), offset, limit)
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, articles(rows))
}
func (h handler) publishedOne(c *gin.Context) {
	v, err := h.service.PublishedBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, article(v))
}
func (h handler) site(c *gin.Context) {
	v, err := h.service.Site(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, v1.SiteResponse{Title: v.Title, Description: v.Description, LogoAssetID: v.LogoAssetID, BrandColor: v.BrandColor, Theme: v.Theme, SEOTitle: v.SEOTitle, SEODescription: v.SEODescription, ShareImageAssetID: v.ShareImageAssetID, Version: v.Version})
}
func (h handler) saveSite(c *gin.Context) {
	var in v1.SiteRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	err := h.service.SaveSite(c.Request.Context(), actor(c), c.Param("organization_id"), application.Site{Title: in.Title, Description: in.Description, LogoAssetID: in.LogoAssetID, BrandColor: in.BrandColor, Theme: in.Theme, SEOTitle: in.SEOTitle, SEODescription: in.SEODescription, ShareImageAssetID: in.ShareImageAssetID, Version: in.ExpectedVersion})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
func (h handler) list(c *gin.Context) {
	q := query(c)
	offset, limit, ok := paging(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	q.Offset = offset
	q.Limit = limit
	q.Search, q.Category, q.Tag, q.Status = c.Query("q"), c.Query("category"), c.Query("tag"), c.Query("status")
	rows, err := h.service.List(c.Request.Context(), q)
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, articles(rows))
}
func (h handler) get(c *gin.Context) {
	v, err := h.service.Get(c.Request.Context(), query(c))
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, article(v))
}
func command(c *gin.Context, in v1.ArticleRequest) application.ArticleCommand {
	return application.ArticleCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), Title: in.Title, Slug: in.Slug, Body: in.Body, Category: in.Category, Tags: in.Tags, Visibility: in.Visibility, ExpectedRevision: in.ExpectedRevision}
}
func (h handler) create(c *gin.Context) {
	var in v1.ArticleRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, err := h.service.Create(c.Request.Context(), command(c, in))
	if err != nil {
		fail(c, err)
		return
	}
	common.Response(c, 201, "article created", article(v))
}
func (h handler) revise(c *gin.Context) {
	var in v1.ArticleRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, err := h.service.Revise(c.Request.Context(), command(c, in))
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, article(v))
}
func (h handler) publish(c *gin.Context) {
	var in v1.PublishRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	err := h.service.Publish(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), ExpectedRevision: in.ExpectedRevision})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
func (h handler) unpublish(c *gin.Context) {
	var in v1.VersionRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	err := h.service.Unpublish(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), ExpectedVersion: in.ExpectedVersion})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
func (h handler) remove(c *gin.Context) {
	var in v1.VersionRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	err := h.service.Delete(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ID: c.Param("id"), ExpectedVersion: in.ExpectedVersion})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
func (h handler) revisions(c *gin.Context) {
	offset, limit, ok := paging(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	q := query(c)
	q.Offset = offset
	q.Limit = limit
	rows, err := h.service.Revisions(c.Request.Context(), q)
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, articles(rows))
}
func (h handler) proposals(c *gin.Context) {
	offset, limit, ok := paging(c)
	if !ok {
		fail(c, application.ErrInvalid)
		return
	}
	q := query(c)
	q.Offset = offset
	q.Limit = limit
	rows, err := h.service.Proposals(c.Request.Context(), q)
	if err != nil {
		fail(c, err)
		return
	}
	out := []v1.ProposalResponse{}
	for _, v := range rows {
		out = append(out, proposal(v))
	}
	common.Success(c, out)
}
func (h handler) propose(c *gin.Context) {
	var in v1.ProposalRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, err := h.service.Propose(c.Request.Context(), application.ProposalCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ArticleID: c.Param("id"), Title: in.Title, Body: in.Body, Category: in.Category, Tags: in.Tags, BaseRevision: in.BaseRevision})
	if err != nil {
		fail(c, err)
		return
	}
	common.Response(c, 201, "proposal created", proposal(v))
}
func (h handler) accept(c *gin.Context) {
	v, err := h.service.AcceptProposal(c.Request.Context(), application.ProposalCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ArticleID: c.Param("id"), ID: c.Param("proposal_id")})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, article(v))
}

func (h handler) reject(c *gin.Context) {
	var in v1.RejectProposalRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	err := h.service.RejectProposal(c.Request.Context(), application.ProposalCommand{ActorID: actor(c), OrganizationID: c.Param("organization_id"), ArticleID: c.Param("id"), ID: c.Param("proposal_id"), Reason: in.Reason})
	if err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
