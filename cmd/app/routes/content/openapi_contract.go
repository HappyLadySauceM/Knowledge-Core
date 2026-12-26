package content

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse

// listArticlesContract documents the registered blog operation.
// listArticlesContract 声明已注册的博客操作契约。
// @Description 默认 data 为数组。传 page=1 时 data 为 v1.ArticlePageResponse，包含 rows 数组和 total 总数。
// @Summary 列出可访问的文章
// @Tags content
// @Produce json
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Param page query int false "传 1 返回 rows 和 total"
// @Param compact query int false "分页时传 1 省略正文、摘要和自定义属性"
// @Param covers query int false "精简分页时传 1 批量返回封面版本和公开状态"
// @Param q query string false "搜索标题与正文"
// @Param status query string false "draft、published 或 changed"
// @Param sort query string false "oldest、published 或 title"
// @Param category query string false "分类别名"
// @Param tag query string false "标签别名"
// @Router /api/v1/admin/articles [get]
func listArticlesContract() {}

// createArticleContract documents the registered blog operation.
// createArticleContract 声明已注册的博客操作契约。
// @Summary 创建草稿与首个版本
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.ArticleRequest true "Request"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 201 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles [post]
func createArticleContract(_ v1.ArticleRequest) {}

// getArticleContract documents the registered blog operation.
// getArticleContract 声明已注册的博客操作契约。
// @Summary 读取文章草稿
// @Tags content
// @Produce json
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id} [get]
func getArticleContract() {}

// reviseArticleContract documents the registered blog operation.
// reviseArticleContract 声明已注册的博客操作契约。
// @Summary 更新草稿并检查基础版本
// @Tags content
// @Produce json
// @Param id path string true "Resource identifier"
// @Accept json
// @Param request body v1.ArticleRequest true "Request"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id} [patch]
func reviseArticleContract(_ v1.ArticleRequest) {}

// deleteArticleContract documents the registered blog operation.
// deleteArticleContract 声明已注册的博客操作契约。
// @Summary 删除文章
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.VersionRequest true "Expected resource version"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id} [delete]
func deleteArticleContract(_ v1.VersionRequest) {}

// publishArticleContract documents the registered blog operation.
// publishArticleContract 声明已注册的博客操作契约。
// @Summary 发布当前已保存版本
// @Tags content
// @Produce json
// @Param id path string true "Resource identifier"
// @Accept json
// @Param request body v1.PublishRequest true "Request"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id}/publish [post]
func publishArticleContract(_ v1.PublishRequest) {}

// unpublishArticleContract documents the registered blog operation.
// unpublishArticleContract 声明已注册的博客操作契约。
// @Summary 撤回公开发布
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.VersionRequest true "Expected resource version"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id}/unpublish [post]
func unpublishArticleContract(_ v1.VersionRequest) {}

// articleRevisionsContract documents the registered blog operation.
// articleRevisionsContract 声明已注册的博客操作契约。
// @Summary 读取文章版本历史
// @Tags content
// @Produce json
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id}/revisions [get]
func articleRevisionsContract() {}

// updateSiteContract documents the registered blog operation.
// updateSiteContract 声明已注册的博客操作契约。
// @Summary 更新站点设置
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.SiteRequest true "Request"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/admin/site [put]
func updateSiteContract(_ v1.SiteRequest) {}

// publishedArticlesContract documents the registered blog operation.
// publishedArticlesContract 声明已注册的博客操作契约。
// @Summary 检索公开发布文章
// @Tags content
// @Produce json
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Param q query string false "搜索关键词"
// @Param limit query int false "每页条数"
// @Param offset query int false "偏移量"
// @Param category query string false "分类别名"
// @Param tag query string false "标签别名"
// @Param exclude query string false "排除的文章别名"
// @Param featured query int false "传 1 仅返回精选文章"
// @Param compact query int false "传 1 仅返回正文前 100 个字符"
// @Param directory query int false "传 1 返回目录元数据，固定每批最多 1000 篇，不含正文和摘要"
// @Router /api/v1/blog/articles [get]
func publishedArticlesContract() {}

// publishedArticleContract documents the registered blog operation.
// publishedArticleContract 声明已注册的博客操作契约。
// @Summary 读取已发布文章版本
// @Tags content
// @Produce json
// @Param slug path string true "Resource identifier"
// @Success 200 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/blog/articles/{slug} [get]
func publishedArticleContract() {}

// siteSettingsContract documents the registered blog operation.
// siteSettingsContract 声明已注册的博客操作契约。
// @Summary 读取公开站点设置
// @Tags content
// @Produce json
// @Success 200 {object} common.BaseResponse{data=v1.SiteResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/blog/site [get]
func siteSettingsContract() {}

// @Summary 读取分类与标签
// @Tags content
// @Success 200 {object} common.BaseResponse{data=[]v1.TermResponse}
// @Router /api/v1/blog/terms [get]
func termsContract() {}

// @Summary 创建分类或标签
// @Tags content
// @Security SessionCookie
// @Param kind path string true "kind"
// @Param slug path string true "slug"
// @Param body body v1.TermRequest true "创建分类或标签"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/terms/{kind}/{slug} [post]
func createTermContract() {}

// @Summary 修改分类或标签名称
// @Tags content
// @Security SessionCookie
// @Param kind path string true "kind"
// @Param slug path string true "slug"
// @Param body body v1.TermRequest true "修改分类或标签名称"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/terms/{kind}/{slug} [patch]
func renameTermContract() {}

// @Summary 删除未引用的分类或标签
// @Tags content
// @Security SessionCookie
// @Param kind path string true "kind"
// @Param slug path string true "slug"
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/terms/{kind}/{slug} [delete]
func deleteTermContract() {}

// @Summary 读取已审核评论
// @Tags content
// @Param slug path string true "slug"
// @Param offset query int false "Offset"
// @Success 200 {object} common.BaseResponse{data=[]v1.CommentResponse}
// @Router /api/v1/blog/articles/{slug}/comments [get]
func publicCommentsContract() {}

// @Summary 提交待审评论
// @Tags content
// @Param slug path string true "slug"
// @Param body body v1.CommentRequest true "提交待审评论，访客需填写昵称，登录用户使用账号昵称"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/blog/articles/{slug}/comments [post]
func submitCommentContract() {}

// @Description 默认 data 为数组。传 page=1 时 data 为 v1.CommentPageResponse，包含 rows 数组和 total 总数。
// @Summary 读取评论队列
// @Tags content
// @Security SessionCookie
// @Param offset query int false "Offset"
// @Success 200 {object} common.BaseResponse{data=[]v1.CommentResponse}
// @Param page query int false "传 1 返回 rows 和 total"
// @Param status query string false "pending、approved 或 rejected"
// @Param limit query int false "每页条数"
// @Router /api/v1/admin/comments [get]
func commentsContract() {}

// @Summary 审核评论及公开回复
// @Tags content
// @Security SessionCookie
// @Param id path string true "id"
// @Param body body v1.ModerateCommentRequest true "审核评论及公开回复"
// @Param X-CSRF-Token header string true "CSRF token"
// @Accept json
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/comments/{id} [patch]
func moderateContract() {}

// @Summary 删除评论
// @Tags content
// @Security SessionCookie
// @Param id path string true "id"
// @Param X-CSRF-Token header string true "CSRF token"
// @Success 200 {object} common.BaseResponse
// @Router /api/v1/admin/comments/{id} [delete]
func deleteCommentContract() {}

// deleteRevisionContract documents removal of one historical revision.
// deleteRevisionContract 声明删除单条文章历史修订的契约。
// @Summary 删除历史修订
// @Tags content
// @Produce json
// @Param id path string true "Article identifier"
// @Param revision path int true "Revision number" minimum(1)
// @Security SessionCookie
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Failure 400,403,404,409,504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id}/revisions/{revision} [delete]
func deleteRevisionContract() {}

// deleteRevisionsContract documents atomic deletion of selected revisions.
// deleteRevisionsContract 声明批量删除选中修订的原子操作。
// @Summary 批量删除文章历史修订
// @Tags content
// @Accept json
// @Produce json
// @Param id path string true "Article identifier"
// @Param request body v1.DeleteRevisionsRequest true "Selected revisions"
// @Security SessionCookie
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Failure 400,403,404,409,504 {object} common.BaseResponse
// @Router /api/v1/admin/articles/{id}/revisions [delete]
func deleteRevisionsContract(_ v1.DeleteRevisionsRequest) {}

// @Summary 读取完整站点设置，包含未显示的社交媒体
// @Tags content
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse{data=v1.SiteResponse}
// @Router /api/v1/admin/site [get]
func ownerSiteContract() {}
