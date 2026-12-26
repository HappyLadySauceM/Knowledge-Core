package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type Service struct{ queries QueryRepository }

func New(q QueryRepository) *Service { return &Service{queries: q} }

// OwnedSiteID returns an empty scope for non-owners or ambiguous memberships.
// OwnedSiteID 在用户不是站主或成员关系不唯一时返回空范围。
func (s *Service) OwnedSiteID(ctx context.Context, user string) (string, error) {
	if !domain.ValidID(user) {
		return "", ErrInvalid
	}
	sites, err := s.queries.ActiveMemberships(ctx, user)
	if err != nil || len(sites) != 1 || !sites[0].IsOwner {
		return "", err
	}
	return sites[0].SiteID, nil
}

func auditEvents(ctx context.Context, tx Transaction, events []domain.Event) error {
	for _, v := range events {
		if err := tx.Audit.Record(ctx, AuditRecord{v.OrganizationID, v.ActorID, v.Action, v.TargetID}); err != nil {
			return err
		}
	}
	return nil
}
