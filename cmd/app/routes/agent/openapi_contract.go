package agent

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse

// connectionsContract documents administrator-only credential-free views.
// connectionsContract 声明仅管理员可读且不含密文的连接视图。
// @Summary 分页读取模型连接（不返回密钥）
// @Tags agent
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.ModelConnectionResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/model-connections [get]
func connectionsContract() {}

// createConnectionContract accepts write-only credentials using a deployment master key.
// createConnectionContract 使用部署主密钥接收仅写凭据。
// @Summary 新建模型连接
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.ModelConnectionRequest true "Configuration; expected_version=0"
// @Success 200 {object} common.BaseResponse{data=v1.ModelConnectionResponse}
// @Failure 400,401,403,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/model-connections [post]
func createConnectionContract(_ v1.ModelConnectionRequest) {}

// updateConnectionContract preserves blank credentials and checks configuration version.
// updateConnectionContract 保留空白凭据并检查配置版本。
// @Summary 修改模型连接（空密钥保留原值）
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Connection"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.ModelConnectionRequest true "Configuration with expected_version"
// @Success 200 {object} common.BaseResponse{data=v1.ModelConnectionResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/model-connections/{id} [patch]
func updateConnectionContract() {}

// removeConnectionContract rejects referenced connections.
// removeConnectionContract 拒绝删除被引用的连接。
// @Summary 删除未引用连接
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Connection"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.VersionRequest true "Expected version"
// @Success 200 {object} common.BaseResponse
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/model-connections/{id} [delete]
func removeConnectionContract() {}

// probeContract invokes a real model without executing tools or changing business data.
// probeContract 调用真实模型，不执行工具或改变业务数据。
// @Summary 验证真实模型连接
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Connection"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.ModelProbeRequest true "Configured model ID"
// @Success 200 {object} common.BaseResponse{data=v1.ModelProbeResponse}
// @Failure 400,401,403,404,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/model-connections/{id}/check [post]
func probeContract(_ v1.ModelProbeRequest) {}

// agentsContract separates Agent identities from human memberships.
// agentsContract 将 Agent 身份与人类成员区分。
// @Summary 分页读取独立 Agent 配置
// @Tags agent
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param offset query int false "Offset" minimum(0)
// @Param limit query int false "Limit" minimum(1) maximum(100) default(50)
// @Success 200 {object} common.BaseResponse{data=[]v1.AgentResponse}
// @Failure 400,401,403,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/agents [get]
func agentsContract() {}

// createAgentContract configures an Agent without granting human roles or tool authority.
// createAgentContract 配置 Agent，不授予人类角色或工具权限。
// @Summary 新建独立 Agent
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.AgentRequest true "Agent configuration; expected_version=0"
// @Success 200 {object} common.BaseResponse{data=v1.AgentResponse}
// @Failure 400,401,403,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/agents [post]
func createAgentContract(_ v1.AgentRequest) {}

// updateAgentContract checks configuration version and supports explicit disablement.
// updateAgentContract 检查配置版本并支持显式停用。
// @Summary 修改或停用 Agent
// @Tags agent
// @Accept json
// @Produce json
// @Security SessionCookie
// @Param organization_id path string true "Organization"
// @Param id path string true "Agent"
// @Param X-CSRF-Token header string true "CSRF token"
// @Param request body v1.AgentRequest true "Agent configuration with expected_version"
// @Success 200 {object} common.BaseResponse{data=v1.AgentResponse}
// @Failure 400,401,403,404,409,503 {object} common.BaseResponse
// @Router /api/v1/organizations/{organization_id}/agents/{id} [patch]
func updateAgentContract() {}
