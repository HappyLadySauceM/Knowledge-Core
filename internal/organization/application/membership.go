package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

// ReadMembership checks the organization policy before exposing role facts to other contexts.
// ReadMembership 在向其他上下文提供角色事实前检查组织策略。
func ReadMembership(ctx context.Context, in contracts.MembershipRequest, tx Transaction) (contracts.MembershipInfo, error) {
	if !domain.ValidID(in.UserID) || !domain.ValidID(in.OrganizationID) {
		return contracts.MembershipInfo{}, domain.ErrInvalid
	}
	org, err := tx.Organizations.LoadOrganization(ctx, in.OrganizationID, SharedLock)
	if err != nil {
		return contracts.MembershipInfo{}, err
	}
	member, err := tx.Memberships.MemberByUser(ctx, in.OrganizationID, in.UserID, SharedLock)
	if err != nil {
		return contracts.MembershipInfo{}, err
	}
	if err = domain.OrganizationAccessPolicy(org, member, domain.Read); err != nil {
		return contracts.MembershipInfo{}, err
	}
	return contracts.MembershipInfo{ID: string(member.Snapshot().ID), Role: string(org.EffectiveRole(member))}, nil
}
