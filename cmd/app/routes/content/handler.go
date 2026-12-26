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
	"unicode/utf8"
)

type handler struct {
	service *application.Service
	assets  *media.Service
}

// Register shares the same services with public readers and authenticated editors.
// Register 为公开读者与经过认证的编辑者接入同一组服务。
func Register(engine *gin.Engine, service *application.Service, auth *identity.Service, cfg config.IdentityConfig, owners *organization.Service, limiter *middleware.IdentityLimiter, assets *media.Service) {
	if service == nil {
		return
	}
	h := handler{service, assets}
	public := engine.Group("/api/v1/blog")
	public.GET("/articles", h.published)
	public.GET("/articles/:slug", h.publishedOne)
	public.GET("/site", h.site)
	if !cfg.Enabled || auth == nil {
		blogRoutes(public, nil, h.service, limiter, cfg.WebBaseURL, auth)
		return
	}
	private := engine.Group("/api/v1/admin", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SiteOwner(owners), middleware.SameOriginCSRF(cfg.WebBaseURL))
	private.GET("/articles", h.list)
	private.POST("/articles", h.create)
	private.GET("/articles/:id", h.get)
	private.PATCH("/articles/:id", h.revise)
	private.DELETE("/articles/:id", h.remove)
	private.POST("/articles/:id/publish", h.publish)
	private.POST("/articles/:id/unpublish", h.unpublish)
	private.GET("/articles/:id/revisions", h.revisions)
	private.DELETE("/articles/:id/revisions/:revision", h.deleteRevision)
	private.DELETE("/articles/:id/revisions", h.deleteRevisions)
	private.GET("/site", h.site)
	private.PUT("/site", h.saveSite)
	dashboardRoutes(private, h.service, assets)
	blogRoutes(public, private, h.service, limiter, cfg.WebBaseURL, auth)
}
func fail(c *gin.Context, err error) {
	if common.FailCommon(c, err) {
		return
	}
	switch {
	case errors.Is(err, media.ErrInvalid), errors.Is(err, application.ErrInvalid), errors.Is(err, organization.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid article request", err))
	case errors.Is(err, application.ErrConflict), errors.Is(err, organization.ErrConflict):
		common.Fail(c, common.NewConflict("article conflicts with the current revision", err))
	case errors.Is(err, media.ErrForbidden), errors.Is(err, application.ErrForbidden), errors.Is(err, organization.ErrForbidden):
		common.Fail(c, common.NewForbidden("resource access denied", err))
	case errors.Is(err, media.ErrNotFound), errors.Is(err, application.ErrNotFound), errors.Is(err, organization.ErrNotFound):
		common.Fail(c, common.NewNotFound("resource not found", err))
	default:
		common.Fail(c, common.NewUnavailable("blog service is temporarily unavailable", err))
	}
}
func article(v application.ArticleView) v1.ArticleResponse {
	count := max(v.BodyLength, utf8.RuneCountInString(v.Body))
	return v1.ArticleResponse{WordCount: count, Autosave: v.Autosave, Minutes: max(1, (count+449)/450), Cover: v.Cover, Summary: v.Summary, Properties: v.Properties, SEOTitle: v.SEOTitle, SEODescription: v.SEODescription, NoIndex: v.NoIndex, CoverPosition: v.CoverPosition, Featured: v.Featured, Closed: v.Closed, PublishedAt: v.PublishedAt, ID: v.ID, Title: v.Title, Slug: v.Slug, Body: v.Body, Category: v.Category, Tags: v.Tags, Revision: v.Revision, PublishedRevision: v.PublishedRevision, Version: v.Version}
}
func articles(rows []application.ArticleView) []v1.ArticleResponse {
	out := make([]v1.ArticleResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, article(v))
	}
	return out
}
func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }
func query(c *gin.Context) application.ArticleQuery {
	return application.ArticleQuery{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id")}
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
	directory := c.Query("directory") == "1"
	if directory {
		limit = 1000
	}
	rows, err := h.service.Browse(c.Request.Context(), application.ArticleQuery{Directory: directory, Compact: c.Query("compact") == "1", Search: c.Query("q"), Category: c.Query("category"), Tag: c.Query("tag"), Offset: offset, Limit: limit}, c.Query("featured") == "1", c.Query("exclude"))
	if err != nil {
		fail(c, err)
		return
	}
	out := articles(rows)
	for i := range out {
		out[i].Properties = ""
	}
	common.Success(c, out)
}
func (h handler) publishedOne(c *gin.Context) {
	v, err := h.service.PublishedBySlug(c.Request.Context(), c.Param("slug"))
	if err != nil {
		fail(c, err)
		return
	}
	v.Properties = ""
	common.Success(c, article(v))
}
func (h handler) site(c *gin.Context) {
	v, err := h.service.Site(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	if c.GetString("site") == "" && v.Discovery != nil && !v.Discovery.GAEnabled {
		public := *v.Discovery
		public.MeasurementID = ""
		v.Discovery = &public
	}
	var socials []v1.SocialLink
	if v.SocialLinks != nil {
		socials = make([]v1.SocialLink, 0, len(v.SocialLinks))
		for _, item := range v.SocialLinks {
			if item.Enabled || c.GetString("site") != "" {
				socials = append(socials, v1.SocialLink(item))
			}
		}
	}
	toLinks := func(items []application.FooterLink) []v1.FooterLink {
		if items == nil {
			return nil
		}
		out := make([]v1.FooterLink, 0, len(items))
		for _, l := range items {
			if !l.Hidden || c.GetString("site") != "" {
				out = append(out, v1.FooterLink(l))
			}
		}
		return out
	}
	var sidebar []v1.SidebarItem
	if v.Sidebar != nil {
		sidebar = make([]v1.SidebarItem, 0, len(v.Sidebar))
		for _, item := range v.Sidebar {
			if !item.Disabled || c.GetString("site") != "" {
				out := v1.SidebarItem{SidebarFields: v1.SidebarFields(item.SidebarFields)}
				for _, l := range item.Links {
					out.Links = append(out.Links, v1.SidebarLink(l))
				}
				sidebar = append(sidebar, out)
			}
		}
	}
	navigation, links := toLinks(v.Navigation), toLinks(v.FooterLinks)
	if links == nil {
		links = []v1.FooterLink{}
	}
	common.Success(c, v1.SiteResponse{Discovery: (*v1.Discovery)(v.Discovery),
		FoundedOn:          v.FoundedOn,
		HomeAnimations:     v.HomeAnimations,
		RegistrationClosed: v.RegistrationClosed,
		IcpNumber:          v.IcpNumber,
		PoliceNumber:       v.PoliceNumber,
		Copyright:          v.Copyright,
		Sidebar:            sidebar, Navigation: navigation, BottomLinks: toLinks(v.BottomLinks),
		SocialLinks: socials,
		FooterLinks: links,
		Avatar:      v.Avatar, Nickname: v.Nickname, Bio: v.Bio, Slogan: v.Slogan, Subtitle: v.Subtitle, Announcement: v.Announcement, Github: v.Github, Website: v.Website, Closed: v.Closed, Icon: v.Icon, Title: v.Title, Description: v.Description, LogoAssetID: v.LogoAssetID, BrandColor: v.BrandColor, Theme: v.Theme, SEOTitle: v.SEOTitle, SEODescription: v.SEODescription, ShareImageAssetID: v.ShareImageAssetID, Version: v.Version})
}
func (h handler) saveSite(c *gin.Context) {
	var in v1.SiteRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	var socials []application.SocialLink
	if in.SocialLinks != nil {
		socials = make([]application.SocialLink, len(in.SocialLinks))
		for i, item := range in.SocialLinks {
			socials[i] = application.SocialLink(item)
		}
	}
	fromLinks := func(items []v1.FooterLink) []application.FooterLink {
		if items == nil {
			return nil
		}
		rows := make([]application.FooterLink, len(items))
		for i, l := range items {
			rows[i] = application.FooterLink(l)
		}
		return rows
	}
	var sidebar []application.SidebarItem
	if in.Sidebar != nil {
		sidebar = make([]application.SidebarItem, len(in.Sidebar))
		for i, item := range in.Sidebar {
			sidebar[i].SidebarFields = application.SidebarFields(item.SidebarFields)
			for _, l := range item.Links {
				sidebar[i].Links = append(sidebar[i].Links, application.SidebarLink(l))
			}
		}
	}
	links := make([]application.FooterLink, len(in.FooterLinks))
	for i, link := range in.FooterLinks {
		links[i] = application.FooterLink(link)
	}
	err := h.service.SaveSite(c.Request.Context(), actor(c), c.GetString("site"), application.Site{Discovery: (*application.Discovery)(in.Discovery),
		FoundedOn:          in.FoundedOn,
		HomeAnimations:     in.HomeAnimations,
		RegistrationClosed: in.RegistrationClosed,
		IcpNumber:          in.IcpNumber,
		PoliceNumber:       in.PoliceNumber,
		Copyright:          in.Copyright,
		Sidebar:            sidebar, Navigation: fromLinks(in.Navigation), BottomLinks: fromLinks(in.BottomLinks),
		SocialLinks: socials,
		FooterLinks: links,
		Avatar:      in.Avatar, Nickname: in.Nickname, Bio: in.Bio, Slogan: in.Slogan, Subtitle: in.Subtitle, Announcement: in.Announcement, Github: in.Github, Website: in.Website, Closed: in.Closed, Icon: in.Icon, Title: in.Title, Description: in.Description, LogoAssetID: in.LogoAssetID, BrandColor: in.BrandColor, Theme: in.Theme, SEOTitle: in.SEOTitle, SEODescription: in.SEODescription, ShareImageAssetID: in.ShareImageAssetID, Version: in.ExpectedVersion})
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
	q.Sort = c.Query("sort")
	if c.Query("page") == "1" {
		q.Compact = c.Query("compact") == "1"
		rows, total, err := h.service.ArticlePage(c.Request.Context(), q)
		if err != nil {
			fail(c, err)
			return
		}
		out := articles(rows)
		if q.Compact && c.Query("covers") == "1" && h.assets != nil {
			var ids []string
			for i := range out {
				if out[i].Cover != "" {
					ids = append(ids, out[i].Cover)
				}
			}
			if len(ids) > 0 {
				assets, err := h.assets.List(c.Request.Context(), media.Query{ActorID: q.ActorID, OrganizationID: q.OrganizationID, IDs: ids, Kind: "image", Limit: len(ids)})
				if err != nil {
					fail(c, err)
					return
				}
				byID := make(map[string]media.AssetView, len(assets))
				for _, asset := range assets {
					byID[asset.ID] = asset
				}
				for i := range out {
					cover := byID[out[i].Cover]
					out[i].CoverGeneration = cover.Generation
					out[i].CoverPublic = cover.Visibility == "public"
				}
			}
		}
		common.Success(c, v1.ArticlePageResponse{Rows: out, Total: total})
		return
	}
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
	return application.ArticleCommand{Autosave: in.Autosave, Cover: in.Cover, Summary: in.Summary, Properties: in.Properties, SEOTitle: in.SEOTitle, SEODescription: in.SEODescription, NoIndex: in.NoIndex, CoverPosition: in.CoverPosition, Featured: in.Featured, Closed: in.Closed, ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id"), Title: in.Title, Slug: in.Slug, Body: in.Body, Category: in.Category, Tags: in.Tags, Visibility: "private", ExpectedRevision: in.ExpectedRevision}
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
	err := h.service.Publish(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id"), ExpectedRevision: in.ExpectedRevision})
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
	err := h.service.Unpublish(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id"), ExpectedVersion: in.ExpectedVersion})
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
	err := h.service.Delete(c.Request.Context(), application.PublishCommand{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id"), ExpectedVersion: in.ExpectedVersion})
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

func (h handler) deleteRevision(c *gin.Context) {
	revision, err := strconv.ParseInt(c.Param("revision"), 10, 64)
	if err != nil || revision < 1 {
		fail(c, application.ErrInvalid)
		return
	}
	if err = h.service.DeleteRevisions(c.Request.Context(), query(c), []int64{revision}); err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}

func (h handler) deleteRevisions(c *gin.Context) {
	var in v1.DeleteRevisionsRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	if err := h.service.DeleteRevisions(c.Request.Context(), query(c), in.Revisions); err != nil {
		fail(c, err)
		return
	}
	common.Success(c, nil)
}
