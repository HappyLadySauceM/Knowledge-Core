// Package application coordinates organization use cases.
// Package application 编排组织管理用例。
package application

import "context"

type Organization struct{ ID, Name, Role string }
type Member struct {
	ID, UserID, Email, DisplayName, Role, Status string
	DepartmentIDs                                []string
	PrimaryDepartmentID                          string
}
type Department struct {
	ID, OrganizationID, ParentID, Name string
	SortOrder                          int
}
type Invitation struct {
	ID, OrganizationID, Email, Role, TokenHash string
	ExpiresAt                                  int64
}
type Mail struct {
	ID, Recipient, Subject, Ciphertext string
	AvailableAt, ExpiresAt             int64
}

// Repository exposes aggregate operations whose implementations own SQL transactions.
// Repository 暴露由基础设施事务实现的聚合操作。
type Repository interface {
	CreateOrganization(context.Context, string, string) (Organization, error)
	Organizations(context.Context, string) ([]Organization, error)
	Organization(context.Context, string, string) (Organization, error)
	RenameOrganization(context.Context, string, string, string) error
	TransferOwnership(context.Context, string, string, string) error
	Members(context.Context, string, string, int, int) ([]Member, int64, error)
	UpdateMember(context.Context, string, string, string, string, string) error
	RemoveMember(context.Context, string, string, string) error
	Departments(context.Context, string, string) ([]Department, error)
	SaveDepartment(context.Context, string, Department) error
	DeleteDepartment(context.Context, string, string, string) error
	SetMemberDepartments(context.Context, string, string, string, []string, string) error
	Invite(context.Context, string, Invitation, Mail) error
	AcceptInvitation(context.Context, string, string, string) error
	ListInvitations(context.Context, string, string) ([]Invitation, error)
	RevokeInvitation(context.Context, string, string, string) error
	Authorize(context.Context, string, string, string) error
	Role(context.Context, string, string) (string, error)
	MemberRole(context.Context, string, string) (string, error)
}
type MailCipher interface{ Seal(string) (string, error) }

// ResourceAuthorizer is implemented by content contexts when resource ACLs exist.
// ResourceAuthorizer 由内容上下文实现，用于在资源 ACL 建立后执行授权。
type ResourceAuthorizer interface {
	CheckResourceAccess(context.Context, string, string, string, string, string) error
}
