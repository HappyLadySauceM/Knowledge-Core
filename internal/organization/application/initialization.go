package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

// InitializeOrganization creates owner membership and organization atomically using bound ports.
// InitializeOrganization 使用绑定端口原子创建所有者成员与组织。
func InitializeOrganization(ctx context.Context, in contracts.InitializationCommand, tx Transaction) (contracts.InitialOrganization, error) {
	if err := tx.Organizations.RequireEmptyDeployment(ctx); err != nil {
		return contracts.InitialOrganization{}, err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	member, err := cryptoutil.NewID()
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	org, err := domain.NewOrganization(domain.OrganizationID(id), in.Name, domain.MembershipID(member), in.UserID)
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	membership, err := domain.NewMembership(domain.MembershipID(member), domain.OrganizationID(id), in.UserID, domain.RoleAdmin)
	if err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = tx.Organizations.InsertOrganization(ctx, org); err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = tx.Memberships.InsertMembership(ctx, membership); err != nil {
		return contracts.InitialOrganization{}, err
	}
	if err = auditEvents(ctx, tx, org.Events()); err != nil {
		return contracts.InitialOrganization{}, err
	}
	return contracts.InitialOrganization{ID: id, Name: org.Snapshot().Name}, nil
}
