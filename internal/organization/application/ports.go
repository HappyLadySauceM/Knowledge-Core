// Package application coordinates tenant-scoped organization use cases.
// Package application 编排组织范围内的业务用例。
package application

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type Organization struct{ ID, Name, Role string }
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
}
type MembershipRepository interface {
	MemberByUser(context.Context, string, string, LockMode) (domain.Membership, error)
	InsertMembership(context.Context, domain.Membership) error
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}

type QueryRepository interface {
	Organizations(context.Context, string) ([]Organization, error)
}
type Transaction struct {
	Organizations OrganizationRepository
	Memberships   MembershipRepository
	Audit         AuditWriter
}
