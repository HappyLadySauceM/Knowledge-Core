// Package v1 contains HTTP DTOs for organization administration.
// Package v1 保存组织管理 HTTP 接口使用的 DTO。
package v1

type OrganizationRequest struct {
	Name string `json:"name" binding:"required,max=160"`
}
type OwnershipRequest struct {
	MembershipID string `json:"membership_id" binding:"required"`
}
type MemberRequest struct {
	Role   string `json:"role" binding:"required,oneof=admin member"`
	Status string `json:"status" binding:"required,oneof=active suspended"`
}
type DepartmentRequest struct {
	Name      string `json:"name" binding:"required,max=160"`
	ParentID  string `json:"parent_id"`
	SortOrder int    `json:"sort_order"`
}
type MembershipDepartmentsRequest struct {
	DepartmentIDs       []string `json:"department_ids"`
	PrimaryDepartmentID string   `json:"primary_department_id"`
}
type InvitationRequest struct {
	Email string `json:"email" binding:"required,max=254"`
	Role  string `json:"role" binding:"required,oneof=admin member"`
}
type AcceptInvitationRequest struct {
	Token string `json:"token" binding:"required,max=128"`
}
type OrganizationResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}
type MemberResponse struct {
	ID                  string   `json:"id"`
	UserID              string   `json:"user_id"`
	Email               string   `json:"email"`
	DisplayName         string   `json:"display_name"`
	Role                string   `json:"role"`
	Status              string   `json:"status"`
	DepartmentIDs       []string `json:"department_ids"`
	PrimaryDepartmentID string   `json:"primary_department_id"`
}
type DepartmentResponse struct {
	ID        string `json:"id"`
	ParentID  string `json:"parent_id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sort_order"`
}
type InvitationResponse struct {
	ID        string `json:"id"`
	Email     string `json:"email"`
	Role      string `json:"role"`
	ExpiresAt int64  `json:"expires_at"`
}
type Page[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Offset int   `json:"offset"`
	Limit  int   `json:"limit"`
}
