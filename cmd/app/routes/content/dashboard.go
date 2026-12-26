package content

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/gin-gonic/gin"
)

func dashboardRoutes(admin *gin.RouterGroup, s *application.Service, assets *media.Service) {
	admin.GET("/dashboard", func(c *gin.Context) {
		ctx := c.Request.Context()
		org := c.GetString("site")
		d, err := s.Dashboard(ctx, org)
		if err == nil {
			d.Media, err = assets.Count(ctx, media.Query{ActorID: actor(c), OrganizationID: org})
		}
		if err != nil {
			fail(c, err)
			return
		}
		common.Success(c, v1.DashboardResponse(d))
	})
	admin.POST("/articles/batch", func(c *gin.Context) {
		var in v1.ArticleBatchRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		results := make([]v1.ArticleBatchResult, 0, len(in.Items))
		for _, item := range in.Items {
			cmd := application.PublishCommand{OrganizationID: c.GetString("site"), ActorID: actor(c), ID: item.ID, ExpectedRevision: item.Revision, ExpectedVersion: item.Version}
			ctx := c.Request.Context()
			var err error
			switch in.Action {
			case "publish":
				err = s.Publish(ctx, cmd)
			case "unpublish":
				err = s.Unpublish(ctx, cmd)
			case "delete":
				err = s.Delete(ctx, cmd)
			default:
				err = application.ErrInvalid
			}
			results = append(results, v1.ArticleBatchResult{ID: item.ID, Success: err == nil})
		}
		common.Success(c, results)
	})
}

// @Summary 读取站点统计
// @Tags content
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=v1.DashboardResponse}
// @Router /api/v1/admin/dashboard [get]
func overviewContract() {}

// @Summary 逐篇批量发布、撤回或删除
// @Tags content
// @Security SessionCookie
// @Param body body v1.ArticleBatchRequest true "操作、文章标识及预期版本"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleBatchResult}
// @Router /api/v1/admin/articles/batch [post]
func batchContract() {}
