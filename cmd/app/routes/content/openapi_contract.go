package content

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse

// listArticlesContract documents the registered blog operation.
// listArticlesContract 声明已注册的博客操作契约。
// @Summary 列出可访问的文章
// @Tags content
// @Produce json
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Param organization_id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles [get]
func listArticlesContract() {}

// createArticleContract documents the registered blog operation.
// createArticleContract 声明已注册的博客操作契约。
// @Summary 创建草稿与首个版本
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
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
// @Router /api/v1/organizations/{organization_id}/articles [post]
func createArticleContract(_ v1.ArticleRequest) {}

// getArticleContract documents the registered blog operation.
// getArticleContract 声明已注册的博客操作契约。
// @Summary 读取文章草稿
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id} [get]
func getArticleContract() {}

// reviseArticleContract documents the registered blog operation.
// reviseArticleContract 声明已注册的博客操作契约。
// @Summary 更新草稿并检查基础版本
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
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
// @Router /api/v1/organizations/{organization_id}/articles/{id} [patch]
func reviseArticleContract(_ v1.ArticleRequest) {}

// deleteArticleContract documents the registered blog operation.
// deleteArticleContract 声明已注册的博客操作契约。
// @Summary 删除文章
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.VersionRequest true "Expected resource version"
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id} [delete]
func deleteArticleContract(_ v1.VersionRequest) {}

// publishArticleContract documents the registered blog operation.
// publishArticleContract 声明已注册的博客操作契约。
// @Summary 发布当前已保存版本
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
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
// @Router /api/v1/organizations/{organization_id}/articles/{id}/publish [post]
func publishArticleContract(_ v1.PublishRequest) {}

// unpublishArticleContract documents the registered blog operation.
// unpublishArticleContract 声明已注册的博客操作契约。
// @Summary 撤回公开发布
// @Tags content
// @Produce json
// @Accept json
// @Param request body v1.VersionRequest true "Expected resource version"
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/unpublish [post]
func unpublishArticleContract(_ v1.VersionRequest) {}

// articleRevisionsContract documents the registered blog operation.
// articleRevisionsContract 声明已注册的博客操作契约。
// @Summary 读取文章版本历史
// @Tags content
// @Produce json
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=[]v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/revisions [get]
func articleRevisionsContract() {}

// articleProposalsContract documents the registered blog operation.
// articleProposalsContract 声明已注册的博客操作契约。
// @Summary 读取修改提案
// @Tags content
// @Produce json
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Page size" minimum(1) maximum(100) default(50)
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=[]v1.ProposalResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/proposals [get]
func articleProposalsContract() {}

// proposeArticleContract documents the registered blog operation.
// proposeArticleContract 声明已注册的博客操作契约。
// @Summary 提交修改提案并保留原草稿
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Accept json
// @Param request body v1.ProposalRequest true "Request"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 201 {object} common.BaseResponse{data=v1.ProposalResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/proposals [post]
func proposeArticleContract(_ v1.ProposalRequest) {}

// acceptArticleProposalContract documents the registered blog operation.
// acceptArticleProposalContract 声明已注册的博客操作契约。
// @Summary 接受提案并检查基础版本冲突
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
// @Param id path string true "Resource identifier"
// @Param proposal_id path string true "Resource identifier"
// @Security SessionCookie
// @Failure 403 {object} common.BaseResponse
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Failure 409 {object} common.BaseResponse
// @Success 200 {object} common.BaseResponse{data=v1.ArticleResponse}
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/proposals/{proposal_id}/accept [post]
func acceptArticleProposalContract() {}

// updateSiteContract documents the registered blog operation.
// updateSiteContract 声明已注册的博客操作契约。
// @Summary 更新站点设置
// @Tags content
// @Produce json
// @Param organization_id path string true "Resource identifier"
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
// @Router /api/v1/organizations/{organization_id}/site [put]
func updateSiteContract(_ v1.SiteRequest) {}

// publishedArticlesContract documents the registered blog operation.
// publishedArticlesContract 声明已注册的博客操作契约。
// @Summary 检索公开发布文章
// @Tags content
// @Produce json
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 504 {object} common.BaseResponse
// @Router /api/v1/blog/articles [get]
func publishedArticlesContract() {}

// publishedArticleContract documents the registered blog operation.
// publishedArticleContract 声明已注册的博客操作契约。
// @Summary 读取已发布文章版本
// @Tags content
// @Produce json
// @Param slug path string true "Resource identifier"
// @Success 200 {object} common.BaseResponse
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

// rejectArticleProposalContract documents a terminal review without modifying the article.
// rejectArticleProposalContract 声明不修改文章的终止审核。
// @Summary 驳回待审核提案
// @Tags content
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization identifier"
// @Param id path string true "Article identifier"
// @Param proposal_id path string true "Proposal identifier"
// @Param request body v1.RejectProposalRequest true "Mandatory rejection reason"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Security SessionCookie
// @Success 200 {object} common.BaseResponse
// @Failure 400 {object} common.BaseResponse
// @Failure 403 {object} common.BaseResponse
// @Failure 404 {object} common.BaseResponse
// @Failure 409 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/articles/{id}/proposals/{proposal_id}/reject [post]
func rejectArticleProposalContract(_ v1.RejectProposalRequest) {}
