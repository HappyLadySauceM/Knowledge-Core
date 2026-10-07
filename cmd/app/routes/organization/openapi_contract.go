package organization

import (
	v1 "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/api/v1"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/types/common"
)

var _ common.BaseResponse

// This file declares Swagger operation contracts for routes registered by Register.
// 本文件声明由 Register 注册的路由对应的 Swagger 契约。

// @Summary List organizations for the current user
// @Summary 列出当前用户加入的组织
// @Tags organization
// @Produce json
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations [get]
func listOrganizationsContract() {}

// @Summary Create an organization and become its owner
// @Summary 创建组织并成为 owner
// @Tags organization
// @Accept json
// @Produce json
// @Param request body v1.OrganizationRequest true "Organization name"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 201 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations [post]
func createOrganizationContract(_ v1.OrganizationRequest) {}

// @Summary Accept an organization invitation
// @Summary 接受组织邀请
// @Tags organization
// @Accept json
// @Produce json
// @Param request body v1.AcceptInvitationRequest true "Invitation token"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organization-invitations/accept [post]
func acceptInvitationContract(_ v1.AcceptInvitationRequest) {}

// @Summary Get an organization
// @Summary 获取组织信息
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id} [get]
func getOrganizationContract() {}

// @Summary Rename an organization
// @Summary 修改组织名称
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body v1.OrganizationRequest true "New organization name"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id} [patch]
func renameOrganizationContract(_ v1.OrganizationRequest) {}

// @Summary Transfer organization ownership
// @Summary 转移组织所有权
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body v1.OwnershipRequest true "Target membership"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/ownership/transfer [post]
func transferOwnershipContract(_ v1.OwnershipRequest) {}

// @Summary List organization members
// @Summary 列出组织成员
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param offset query int false "Page offset"
// @Param limit query int false "Page size, at most 100"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/members [get]
func listMembersContract() {}

// @Summary Change a member role or status
// @Summary 修改成员角色或状态
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param membership_id path string true "Membership ID"
// @Param request body v1.MemberRequest true "Role and status"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/members/{membership_id} [patch]
func updateMemberContract(_ v1.MemberRequest) {}

// @Summary Remove a member or leave an organization
// @Summary 移除成员或退出组织
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param membership_id path string true "Membership ID"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/members/{membership_id} [delete]
func removeMemberContract() {}

// @Summary Replace a member's department assignments
// @Summary 替换成员的部门归属
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param membership_id path string true "Membership ID"
// @Param request body v1.MembershipDepartmentsRequest true "Department IDs and primary department"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/members/{membership_id}/departments [put]
func setMemberDepartmentsContract(_ v1.MembershipDepartmentsRequest) {}

// @Summary List organization departments
// @Summary 列出组织部门
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/departments [get]
func listDepartmentsContract() {}

// @Summary Create a department
// @Summary 创建部门
// @Description Parent ancestry is limited to 1024 nodes; invalid or oversized hierarchies return 400.
// @Description 父节点祖先最多 1024 个；非法或超限的层级返回 400。
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body v1.DepartmentRequest true "Department details"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 201 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 400 {object} common.BaseResponse "Invalid or oversized department hierarchy"
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/departments [post]
func createDepartmentContract(_ v1.DepartmentRequest) {}

// @Summary Update a department
// @Summary 修改部门
// @Description Parent ancestry is limited to 1024 nodes; invalid or oversized hierarchies return 400.
// @Description 父节点祖先最多 1024 个；非法或超限的层级返回 400。
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param department_id path string true "Department ID"
// @Param request body v1.DepartmentRequest true "Department details"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 400 {object} common.BaseResponse "Invalid or oversized department hierarchy"
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/departments/{department_id} [patch]
func updateDepartmentContract(_ v1.DepartmentRequest) {}

// @Summary Delete an empty department
// @Summary 删除没有子部门或成员的部门
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param department_id path string true "Department ID"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/departments/{department_id} [delete]
func deleteDepartmentContract() {}

// @Summary List pending organization invitations
// @Summary 列出待处理的组织邀请
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/invitations [get]
func listInvitationsContract() {}

// @Summary Invite a verified account to an organization
// @Summary 邀请已验证账号加入组织
// @Tags organization
// @Accept json
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param request body v1.InvitationRequest true "Invitation email and role"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 202 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 413 {object} common.BaseResponse "Request body exceeds the allowed limit"
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/invitations [post]
func createInvitationContract(_ v1.InvitationRequest) {}

// @Summary Revoke a pending invitation
// @Summary 撤销待处理的组织邀请
// @Tags organization
// @Produce json
// @Param organization_id path string true "Organization ID"
// @Param invitation_id path string true "Invitation ID"
// @Param X-CSRF-Token header string true "Current CSRF token"
// @Success 200 {object} common.BaseResponse
// @Security SessionCookie
// @Failure 504 {object} common.BaseResponse "Request deadline exceeded"
// @Router /api/v1/organizations/{organization_id}/invitations/{invitation_id} [delete]
func revokeInvitationContract() {}
