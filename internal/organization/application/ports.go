// Package application coordinates tenant-scoped organization use cases.
// Package application 编排组织范围内的业务用例。
package application

import (
	"context"

	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/contracts"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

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
	ID, OrganizationID, Email, Role string
	ExpiresAt                       int64
}
type MemberCommand struct{ ActorID, OrganizationID, MembershipID, Role, Status string }
type DepartmentCommand struct {
	ActorID, OrganizationID, DepartmentID, ParentID, Name string
	SortOrder                                             int
}
type AssignDepartmentsCommand struct {
	ActorID, OrganizationID, MembershipID string
	DepartmentIDs                         []string
	PrimaryDepartmentID                   string
}
type InviteCommand struct{ ActorID, OrganizationID, Email, Role string }
type AcceptCommand struct{ UserID, Token string }
type CreateCommand struct{ UserID, Name string }
type OrganizationQuery struct{ UserID, OrganizationID string }
type MembersQuery struct {
	UserID, OrganizationID string
	Offset, Limit          int
}
type RenameCommand struct{ ActorID, OrganizationID, Name string }
type TransferCommand struct {
	ActorID, OrganizationID, MembershipID string
	AuthTime                              int64
}
type RemoveMemberCommand struct{ ActorID, OrganizationID, MembershipID string }
type DeleteDepartmentCommand struct{ ActorID, OrganizationID, DepartmentID string }
type RevokeInvitationCommand struct{ ActorID, OrganizationID, InvitationID string }
type LockMode int

const (
	NoLock LockMode = iota
	SharedLock
	ExclusiveLock
)

type OrganizationRepository interface {
	RequireEmptyDeployment(context.Context) error
	LoadOrganization(context.Context, string, LockMode) (domain.Organization, error)
	InsertOrganization(context.Context, domain.Organization) error
	SaveOrganization(context.Context, domain.Organization) error
	LockTopology(context.Context, string, LockMode) error
}
type MembershipRepository interface {
	LoadMembers(context.Context, string, string, string, LockMode) ([]domain.Membership, error)
	MemberByUser(context.Context, string, string, LockMode) (domain.Membership, error)
	InsertMembership(context.Context, domain.Membership) error
	SaveMembership(context.Context, domain.Membership) error
}
type DepartmentRepository interface {
	LoadDepartment(context.Context, string, string) (domain.Department, error)
	Ancestors(context.Context, string, string) ([]domain.DepartmentState, error)
	DepartmentReferences(context.Context, string, string) (bool, bool, error)
	InsertDepartment(context.Context, domain.Department) error
	SaveDepartment(context.Context, domain.Department) error
	RemoveDepartment(context.Context, string, string) error
}
type InvitationRepository interface {
	LoadInvitation(context.Context, string, string, LockMode) (domain.Invitation, error)
	InvitationByDigest(context.Context, string, LockMode) (domain.Invitation, error)
	InsertInvitation(context.Context, domain.Invitation) error
	SaveInvitation(context.Context, domain.Invitation) error
}
type QueryRepository interface {
	Organizations(context.Context, string) ([]Organization, error)
	Members(context.Context, string, int, int) ([]Member, int64, error)
	Departments(context.Context, string) ([]Department, error)
	Invitations(context.Context, string) ([]Invitation, error)
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Transaction struct {
	Eligibility   identity.AccountEligibility
	Organizations OrganizationRepository
	Memberships   MembershipRepository
	Departments   DepartmentRepository
	Invitations   InvitationRepository
	Queries       QueryRepository
	Emails        notification.EmailQueue
	Audit         AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
	Read(context.Context, func(Transaction) error) error
}
type Tracer interface {
	Start(context.Context, string) (context.Context, func(error))
}

type Dependencies struct {
	Tracer        Tracer
	Work          UnitOfWork
	Queries       QueryRepository
	Invitations   InvitationRepository
	Directory     identity.Directory
	EmailPreparer notification.EmailPreparer
}
