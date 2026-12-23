package content

import (
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	"github.com/gin-gonic/gin"
)

type BatchItem struct {
	ID       string `json:"id" binding:"required"`
	Revision int64  `json:"revision" binding:"gt=0"`
	Version  int64  `json:"version" binding:"gt=0"`
}
type BatchRequest struct {
	Action string      `json:"action" binding:"oneof=publish unpublish delete"`
	Items  []BatchItem `json:"items" binding:"min=1,max=50,dive"`
}
type BatchResult struct {
	ID      string `json:"id"`
	Success bool   `json:"success"`
}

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
		common.Success(c, d)
	})
	admin.POST("/articles/batch", func(c *gin.Context) {
		var in BatchRequest
		if !common.DecodeJSON(c, &in) {
			return
		}
		results := make([]BatchResult, 0, len(in.Items))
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
			results = append(results, BatchResult{item.ID, err == nil})
		}
		common.Success(c, results)
	})
}

// @Summary 读取站点统计
// @Tags content
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=application.Dashboard}
// @Router /api/v1/admin/dashboard [get]
func overviewContract() {}

// @Summary 逐篇批量发布、撤回或删除
// @Tags content
// @Security SessionCookie
// @Param body body BatchRequest true "操作、文章标识及预期版本"
// @Success 200 {object} common.BaseResponse{data=[]BatchResult}
// @Router /api/v1/admin/articles/batch [post]
func batchContract() {}
