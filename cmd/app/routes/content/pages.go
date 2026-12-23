package content

import (
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/gin-gonic/gin"
	"strconv"
)

type PageSave struct {
	application.PageInput
	Version int64 `json:"version,omitempty"`
}
type PageAction struct {
	Version  int64 `json:"version"`
	Revision int64 `json:"revision,omitempty"`
}

func pageRoutes(public, admin *gin.RouterGroup, s *application.Service) {
	respond := func(c *gin.Context, v any, e error) {
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, v)
	}
	public.GET("/pages", func(c *gin.Context) {
		v, e := s.PublicPages(c.Request.Context(), "")
		respond(c, v, e)
	})
	public.GET("/pages/:slug", func(c *gin.Context) {
		v, e := s.PublicPages(c.Request.Context(), c.Param("slug"))
		if e != nil {
			fail(c, e)
			return
		}
		common.Success(c, v[0])
	})
	if admin == nil {
		return
	}
	owner := func(c *gin.Context) application.PageOwner {
		return application.PageOwner{Org: c.GetString("site"), Actor: actor(c)}
	}
	list := func(c *gin.Context) {
		v, e := s.Pages(c.Request.Context(), owner(c), c.Param("id"))
		respond(c, v, e)
	}
	admin.GET("/pages", list)
	admin.GET("/pages/:id/revisions", list)
	admin.GET("/pages/:id", func(c *gin.Context) {
		rev, e := strconv.ParseInt(c.DefaultQuery("revision", "0"), 10, 64)
		if e != nil || rev < 0 {
			fail(c, application.ErrInvalid)
			return
		}
		v, e := s.Page(c.Request.Context(), owner(c), c.Param("id"), rev)
		respond(c, v, e)
	})
	handle := func(action string) gin.HandlerFunc {
		return func(c *gin.Context) {
			var in PageSave
			var op PageAction
			if action == "create" || action == "update" {
				if !common.DecodeBoundedJSON(c, &in, 1<<20) {
					return
				}
				op.Version = in.Version
			} else if !common.DecodeJSON(c, &op) {
				return
			}
			v, e := s.ChangePage(c.Request.Context(), owner(c), action, application.PageChange{ID: c.Param("id"), Version: op.Version, Revision: op.Revision}, in.PageInput)
			respond(c, v, e)
		}
	}
	admin.POST("/pages", handle("create"))
	admin.PUT("/pages/:id", handle("update"))
	for _, action := range []string{"publish", "unpublish", "restore", "reset"} {
		admin.POST("/pages/:id/"+action, handle(action))
	}
	admin.DELETE("/pages/:id", handle("delete"))
}

// @Summary 公开页面目录
// @Tags content
// @Success 200 {object} common.BaseResponse{data=[]application.PageView}
// @Router /api/v1/blog/pages [get]
func publishedPagesContract() {}

// @Summary 公开页面内容
// @Tags content
// @Param slug path string true "页面标识"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/blog/pages/{slug} [get]
func publishedPageContract() {}

// @Summary 页面管理列表
// @Tags content
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=[]application.PageView}
// @Router /api/v1/admin/pages [get]
func pagesContract() {}

// @Summary 读取页面源码
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param revision query int false "修订号"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id} [get]
func pageContract() {}

// @Summary 页面历史版本
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Success 200 {object} common.BaseResponse{data=[]application.PageView}
// @Router /api/v1/admin/pages/{id}/revisions [get]
func pageHistoryContract() {}

// @Summary 创建页面草稿
// @Tags content
// @Security SessionCookie
// @Param body body PageSave true "创建页面草稿"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages [post]
func createPageContract() {}

// @Summary 保存页面草稿
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param body body PageSave true "保存页面草稿"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id} [put]
func updatePageContract() {}

// @Summary 删除已解绑的未发布页面
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param body body PageAction true "删除已解绑的未发布页面"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id} [delete]
func deletePageContract() {}

// @Summary 发布页面
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param body body PageAction true "发布页面"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id}/publish [post]
func publishPageContract() {}

// @Summary 撤回页面
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param body body PageAction true "撤回页面"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id}/unpublish [post]
func unpublishPageContract() {}

// @Summary 恢复页面
// @Tags content
// @Security SessionCookie
// @Param id path string true "页面标识"
// @Param body body PageAction true "恢复页面"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id}/restore [post]
func restorePageContract() {}

// @Summary 恢复内置页面示例为新草稿
// @Tags content
// @Security SessionCookie
// @Param id path string true "内置页面标识"
// @Param body body PageAction true "当前版本"
// @Success 200 {object} common.BaseResponse{data=application.PageView}
// @Router /api/v1/admin/pages/{id}/reset [post]
func resetPageContract() {}
