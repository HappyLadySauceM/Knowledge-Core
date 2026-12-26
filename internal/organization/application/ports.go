// Package application coordinates site initialization and membership checks.
// Package application 编排站点初始化与成员资格校验。
package application

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type SiteMembership struct {
	SiteID  string
	IsOwner bool
}

type OrganizationRepository interface {
	RequireEmptyDeployment(context.Context) error
	LoadOrganization(context.Context, string) (domain.Organization, error)
	InsertOrganization(context.Context, domain.Organization) error
}
type MembershipRepository interface {
	MemberByUser(context.Context, string, string) (domain.Membership, error)
	InsertMembership(context.Context, domain.Membership) error
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}

type QueryRepository interface {
	ActiveMemberships(context.Context, string) ([]SiteMembership, error)
}
type Transaction struct {
	Organizations OrganizationRepository
	Memberships   MembershipRepository
	Audit         AuditWriter
}
