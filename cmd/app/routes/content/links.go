package content

import (
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/gin-gonic/gin"
	"time"
)

func linkRoutes(public, admin *gin.RouterGroup, s *application.Service, limiter *middleware.IdentityLimiter, origin string) {
	public.GET("/links", func(c *gin.Context) {
		rows, err := s.FriendLinks(c.Request.Context(), "approved")
		common.Result(c, fail, common.MapSlice(rows, friendResponse), err)
	})
	if admin == nil {
		return
	}
	public.POST("/links/applications", middleware.SameOriginCSRF(origin), limiter.RateLimit("blog-links", 5, time.Minute, nil), func(c *gin.Context) {
		var v v1.FriendRequest
		if !common.DecodeJSON(c, &v) {
			return
		}
		_, err := s.AddFriend(c.Request.Context(), application.FriendInput(v), "", 0, true)
		common.Result(c, fail, nil, err)
	})
	admin.GET("/links", func(c *gin.Context) {
		rows, err := s.FriendLinks(c.Request.Context(), c.Query("status"))
		common.Result(c, fail, common.MapSlice(rows, friendResponse), err)
	})
	admin.POST("/links", func(c *gin.Context) {
		var v v1.FriendCreateRequest
		if !common.DecodeJSON(c, &v) {
			return
		}
		row, err := s.AddFriend(c.Request.Context(), application.FriendInput(v.FriendRequest), v.Category, v.Priority, false)
		common.Result(c, fail, friendResponse(row), err)
	})
	admin.PATCH("/links/:id", func(c *gin.Context) {
		var v v1.FriendPatchRequest
		if !common.DecodeJSON(c, &v) {
			return
		}
		row, err := s.EditFriend(c.Request.Context(), c.Param("id"), application.FriendPatch(v))
		common.Result(c, fail, friendResponse(row), err)
	})
	admin.DELETE("/links/:id", func(c *gin.Context) {
		var v v1.FriendDeleteRequest
		if !common.DecodeJSON(c, &v) {
			return
		}
		common.Result(c, fail, nil, s.DeleteFriend(c.Request.Context(), c.Param("id"), v.Version))
	})
}

// @Summary 公开友链
// @Tags content
// @Success 200 {object} common.BaseResponse{data=[]v1.FriendResponse}
// @Router /api/v1/blog/links [get]
func publicLinksContract() {}

// @Summary 申请友链
// @Tags content
// @Param body body v1.FriendRequest true "申请友链"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/blog/links/applications [post]
func applyLinkContract() {}

// @Summary 管理友链
// @Tags content
// @Security SessionCookie
// @Param status query string false "审核状态"
// @Success 200 {object} common.BaseResponse{data=[]v1.FriendResponse}
// @Router /api/v1/admin/links [get]
func listLinksContract() {}

// @Summary 新增友链
// @Tags content
// @Security SessionCookie
// @Param body body v1.FriendCreateRequest true "新增友链"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse{data=v1.FriendResponse}
// @Router /api/v1/admin/links [post]
func createLinkContract() {}

// @Summary 修改或审核友链
// @Tags content
// @Security SessionCookie
// @Param id path string true "友链标识"
// @Param body body v1.FriendPatchRequest true "修改或审核友链"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse{data=v1.FriendResponse}
// @Router /api/v1/admin/links/{id} [patch]
func editLinkContract() {}

// @Summary 删除友链
// @Tags content
// @Security SessionCookie
// @Param id path string true "友链标识"
// @Param body body v1.FriendDeleteRequest true "删除友链"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/links/{id} [delete]
func deleteLinkContract() {}

func friendResponse(v application.FriendLink) v1.FriendResponse {
	return v1.FriendResponse{FriendRequest: v1.FriendRequest(v.FriendInput), ID: v.ID, Category: v.Category, Priority: v.Priority, Status: v.Status, Version: v.Version, CreatedAt: v.CreatedAt}
}
