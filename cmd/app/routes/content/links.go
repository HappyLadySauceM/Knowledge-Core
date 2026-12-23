package content

import (
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/middleware"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/gin-gonic/gin"
	"time"
)

type FriendCreate struct {
	application.FriendInput
	Category string `json:"category"`
	Priority int    `json:"priority"`
}
type FriendDelete struct {
	Version int64 `json:"version"`
}

func linkRoutes(public, admin *gin.RouterGroup, s *application.Service, limiter *middleware.IdentityLimiter, origin string) {
	respond := func(c *gin.Context, v any, err error) {
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, v)
	}
	public.GET("/links", func(c *gin.Context) {
		rows, err := s.FriendLinks(c.Request.Context(), "approved")
		respond(c, rows, err)
	})
	if admin == nil {
		return
	}
	public.POST("/links/applications", middleware.SameOriginCSRF(origin), limiter.RateLimit("blog-links", 5, time.Minute, nil), func(c *gin.Context) {
		var v application.FriendInput
		if !common.DecodeJSON(c, &v) {
			return
		}
		_, err := s.AddFriend(c.Request.Context(), v, "", 0, true)
		respond(c, nil, err)
	})
	admin.GET("/links", func(c *gin.Context) {
		rows, err := s.FriendLinks(c.Request.Context(), c.Query("status"))
		respond(c, rows, err)
	})
	admin.POST("/links", func(c *gin.Context) {
		var v FriendCreate
		if !common.DecodeJSON(c, &v) {
			return
		}
		row, err := s.AddFriend(c.Request.Context(), v.FriendInput, v.Category, v.Priority, false)
		respond(c, row, err)
	})
	admin.PATCH("/links/:id", func(c *gin.Context) {
		var v application.FriendPatch
		if !common.DecodeJSON(c, &v) {
			return
		}
		row, err := s.EditFriend(c.Request.Context(), c.Param("id"), v)
		respond(c, row, err)
	})
	admin.DELETE("/links/:id", func(c *gin.Context) {
		var v FriendDelete
		if !common.DecodeJSON(c, &v) {
			return
		}
		respond(c, nil, s.DeleteFriend(c.Request.Context(), c.Param("id"), v.Version))
	})
}

// @Summary 公开友链
// @Tags content
// @Success 200 {object} common.BaseResponse{data=[]application.FriendLink}
// @Router /api/v1/blog/links [get]
func publicLinksContract() {}

// @Summary 申请友链
// @Tags content
// @Param body body application.FriendInput true "申请友链"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/blog/links/applications [post]
func applyLinkContract() {}

// @Summary 管理友链
// @Tags content
// @Security SessionCookie
// @Param status query string false "审核状态"
// @Success 200 {object} common.BaseResponse{data=[]application.FriendLink}
// @Router /api/v1/admin/links [get]
func listLinksContract() {}

// @Summary 新增友链
// @Tags content
// @Security SessionCookie
// @Param body body FriendCreate true "新增友链"
// @Success 200 {object} common.BaseResponse{data=application.FriendLink}
// @Router /api/v1/admin/links [post]
func createLinkContract() {}

// @Summary 修改或审核友链
// @Tags content
// @Security SessionCookie
// @Param id path string true "友链标识"
// @Param body body application.FriendPatch true "修改或审核友链"
// @Success 200 {object} common.BaseResponse{data=application.FriendLink}
// @Router /api/v1/admin/links/{id} [patch]
func editLinkContract() {}

// @Summary 删除友链
// @Tags content
// @Security SessionCookie
// @Param id path string true "友链标识"
// @Param body body FriendDelete true "删除友链"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/links/{id} [delete]
func deleteLinkContract() {}
