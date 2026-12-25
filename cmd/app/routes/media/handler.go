// Package media exposes bounded byte transfers and authorized attachment metadata.
// Package media 暴露有界字节传输和经过授权的附件元数据。
package media

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/gin-gonic/gin"
	"mime"
	"net/http"
	"strconv"
	"time"
)

type handler struct{ service *application.Service }

// Register leaves public byte access subject to current persisted visibility on every request.
// Register 使每次公开字节读取均受当前持久可见性约束。
func Register(engine *gin.Engine, service *application.Service, auth *identity.Service, cfg config.IdentityConfig, owners *organization.Service) {
	if service == nil {
		return
	}
	h := handler{service}
	engine.GET("/api/v1/files/:id/bytes", h.publicBytes)
	if !cfg.Enabled || auth == nil {
		return
	}
	g := engine.Group("/api/v1/admin", middleware.NoStore(), middleware.IdentityAuth(auth), middleware.SiteOwner(owners), middleware.SameOriginCSRF(cfg.WebBaseURL))
	g.GET("/files", h.list)
	g.GET("/files/:id", h.get)
	g.GET("/files/:id/bytes", h.bytes)
	g.GET("/files/:id/references", h.references)
	g.PATCH("/files/:id", h.update)
	g.DELETE("/files/:id", h.remove)
	g.POST("/files/batch", h.batch)
	g.POST("/uploads", h.begin)
	g.POST("/uploads/batch", h.beginBatch)
	g.PUT("/uploads/:upload_id/bytes", h.put)
	g.DELETE("/uploads/:upload_id", h.cancel)
}
func fail(c *gin.Context, err error) {
	if common.FailCommon(c, err) {
		return
	}
	switch {
	case errors.Is(err, application.ErrInvalid), errors.Is(err, organization.ErrInvalid):
		common.Fail(c, common.NewBadRequest("invalid attachment request", err))
	case errors.Is(err, application.ErrConflict):
		common.Fail(c, common.NewConflict("attachment generation changed", err))
	case errors.Is(err, application.ErrReferenced):
		common.Fail(c, common.NewConflict("attachment is referenced or public replacement requires confirmation", err))
	case errors.Is(err, application.ErrQuota):
		common.Fail(c, common.NewConflict("attachment quota or staging capacity exhausted", err))
	case errors.Is(err, application.ErrTooLarge):
		common.Fail(c, common.NewTooLarge("attachment exceeds the allowed size", err))
	case errors.Is(err, application.ErrForbidden), errors.Is(err, organization.ErrForbidden):
		common.Fail(c, common.NewForbidden("attachment access denied", err))
	case errors.Is(err, application.ErrNotFound), errors.Is(err, organization.ErrNotFound):
		common.Fail(c, common.NewNotFound("attachment not found", err))
	default:
		common.Fail(c, common.NewUnavailable("attachment service unavailable", err))
	}
}
func actor(c *gin.Context) string { p, _ := middleware.CurrentPrincipal(c); return p.UserID }
func asset(v application.AssetView) v1.AssetResponse {
	return v1.AssetResponse{ID: v.ID, OwnerID: v.OwnerID, Name: v.Name, MIME: v.MIME, Kind: v.Kind, Visibility: v.Visibility, Size: v.Size, Generation: v.Generation, Digest: v.Digest}
}
func listQuery(c *gin.Context) (application.Query, error) {
	offset, limit := 0, 50
	var err error
	if v := c.Query("offset"); v != "" {
		offset, err = strconv.Atoi(v)
	}
	if err == nil {
		if v := c.Query("limit"); v != "" {
			limit, err = strconv.Atoi(v)
		}
	}
	if err != nil {
		return application.Query{}, application.ErrInvalid
	}
	return application.Query{ActorID: actor(c), OrganizationID: c.GetString("site"), Offset: offset, Limit: limit}, nil
}
func (h handler) list(c *gin.Context) {
	q, err := listQuery(c)
	if err != nil {
		fail(c, err)
		return
	}
	q.Search, q.Kind, q.Visibility = c.Query("q"), c.Query("kind"), c.Query("visibility")
	rows, err := h.service.List(c.Request.Context(), q)
	if err != nil {
		fail(c, err)
		return
	}
	out := make([]v1.AssetResponse, 0, len(rows))
	for _, v := range rows {
		out = append(out, asset(v))
	}
	common.Success(c, out)
}
func (h handler) get(c *gin.Context) {
	v, e := h.service.Get(c.Request.Context(), actor(c), c.GetString("site"), c.Param("id"))
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, asset(v))
}
func (h handler) references(c *gin.Context) {
	rows, e := h.service.References(c.Request.Context(), actor(c), c.GetString("site"), c.Param("id"))
	if e != nil {
		fail(c, e)
		return
	}
	out := make([]v1.AssetReferenceResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, v1.AssetReferenceResponse{Kind: r.Kind, ID: r.ConsumerID, Slot: r.Slot, Title: r.Title, Public: r.Public})
	}
	common.Success(c, out)
}
func (h handler) command(c *gin.Context, in v1.UploadRequest) application.UploadCommand {
	return application.UploadCommand{ActorID: actor(c), OrganizationID: c.GetString("site"), AssetID: in.AssetID, Name: in.Name, Size: in.Size, ExpectedGeneration: in.ExpectedGeneration, ConfirmPublicReplacement: in.ConfirmPublicReplacement, TextEdit: in.TextEdit}
}
func upload(v application.UploadView) v1.UploadResponse {
	return v1.UploadResponse{ID: v.ID, AssetID: v.AssetID, ExpiresAt: v.ExpiresAt.Unix()}
}
func (h handler) begin(c *gin.Context) {
	var in v1.UploadRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, e := h.service.Begin(c.Request.Context(), h.command(c, in))
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, upload(v))
}
func safeItemError(e error) string {
	switch {
	case errors.Is(e, application.ErrQuota):
		return "quota_exceeded"
	case errors.Is(e, application.ErrConflict):
		return "conflict"
	case errors.Is(e, application.ErrReferenced):
		return "referenced"
	case errors.Is(e, application.ErrInvalid):
		return "invalid"
	case errors.Is(e, application.ErrForbidden), errors.Is(e, organization.ErrForbidden):
		return "forbidden"
	case errors.Is(e, application.ErrNotFound):
		return "not_found"
	default:
		return "unavailable"
	}
}
func (h handler) beginBatch(c *gin.Context) {
	var in v1.UploadBatchRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	var size int64
	for _, f := range in.Files {
		if f.Size > 100<<20-size {
			fail(c, application.ErrInvalid)
			return
		}
		size += f.Size
	}
	out := make([]v1.UploadItemResponse, 0, len(in.Files))
	for i, f := range in.Files {
		v, e := h.service.Begin(c.Request.Context(), h.command(c, f))
		item := v1.UploadItemResponse{Index: i}
		if e != nil {
			item.Error = safeItemError(e)
		} else {
			value := upload(v)
			item.Upload = &value
		}
		out = append(out, item)
	}
	common.Success(c, out)
}
func (h handler) put(c *gin.Context) {
	v, e := h.service.UploadBytes(c.Request.Context(), actor(c), c.GetString("site"), c.Param("upload_id"), c.Request.Body)
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, asset(v))
}
func (h handler) cancel(c *gin.Context) {
	e := h.service.CancelUpload(c.Request.Context(), actor(c), c.GetString("site"), c.Param("upload_id"))
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, nil)
}
func (h handler) mutation(c *gin.Context, in v1.AssetMutationRequest) application.Mutation {
	return application.Mutation{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: c.Param("id"), Name: in.Name, Visibility: in.Visibility, ExpectedGeneration: in.ExpectedGeneration}
}
func (h handler) update(c *gin.Context) {
	var in v1.AssetMutationRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	v, e := h.service.Update(c.Request.Context(), h.mutation(c, in))
	if e != nil {
		fail(c, e)
		return
	}
	common.Success(c, asset(v))
}
func (h handler) remove(c *gin.Context) {
	var in v1.AssetMutationRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	if e := h.service.Delete(c.Request.Context(), h.mutation(c, in)); e != nil {
		fail(c, e)
		return
	}
	common.Success(c, nil)
}
func (h handler) batch(c *gin.Context) {
	var in v1.AssetBatchRequest
	if !common.DecodeJSON(c, &in) {
		return
	}
	out := make([]v1.AssetBatchResult, 0, len(in.Items))
	for _, v := range in.Items {
		cmd := application.Mutation{ActorID: actor(c), OrganizationID: c.GetString("site"), ID: v.ID, ExpectedGeneration: v.ExpectedGeneration}
		r := v1.AssetBatchResult{ID: v.ID}
		var e error
		if in.Action == "delete" {
			e = h.service.Delete(c.Request.Context(), cmd)
		} else {
			cmd.Visibility = in.Action
			var a application.AssetView
			a, e = h.service.Update(c.Request.Context(), cmd)
			if e == nil {
				value := asset(a)
				r.Asset = &value
			}
		}
		if e != nil {
			r.Error = safeItemError(e)
		}
		out = append(out, r)
	}
	common.Success(c, out)
}
func (h handler) bytes(c *gin.Context)       { h.serve(c, false) }
func (h handler) publicBytes(c *gin.Context) { h.serve(c, true) }
func (h handler) serve(c *gin.Context, public bool) {
	thumb := c.Query("thumb")
	var size int
	if thumb != "" {
		size, _ = strconv.Atoi(thumb)
		if size == 0 || strconv.Itoa(size) != thumb {
			fail(c, application.ErrInvalid)
			return
		}
	}
	etag := func(v application.AssetView) string {
		tag := "g" + strconv.FormatInt(v.Generation, 10) + "-" + v.Digest
		if thumb != "" {
			tag += "-thumb1-" + thumb
		}
		return `"` + tag + `"`
	}
	unchanged := func(v application.AssetView) bool {
		return c.GetHeader("If-None-Match") == etag(v) && c.GetHeader("If-Match") == ""
	}
	v, body, e := h.service.OpenDisplay(c.Request.Context(), actor(c), c.GetString("site"), c.Param("id"), public, size, unchanged)
	if e != nil {
		fail(c, e)
		return
	}
	c.Header("ETag", etag(v))
	if public && v.Kind == "image" {
		c.Header("Cache-Control", "private, max-age=60, must-revalidate")
	} else if public {
		c.Header("Cache-Control", "public, max-age=0, must-revalidate")
	} else if thumb != "" {
		c.Header("Cache-Control", "private, no-cache, must-revalidate")
		c.Writer.Header().Add("Vary", "Cookie")
	} else {
		c.Header("Cache-Control", "private, no-store")
	}
	if body == nil {
		c.Status(http.StatusNotModified)
		return
	}
	defer body.Close()
	c.Header("Content-Type", v.MIME)
	if thumb != "" {
		c.Header("Content-Disposition", "inline")
	} else {
		c.Header("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": v.Name}))
	}
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(c.Writer, c.Request, v.Name, time.Time{}, body)
}
