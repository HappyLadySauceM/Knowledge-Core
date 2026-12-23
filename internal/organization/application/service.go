package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type Service struct{ queries QueryRepository }

func New(q QueryRepository) *Service { return &Service{queries: q} }
func (s *Service) List(ctx context.Context, user string) ([]Organization, error) {
	if !domain.ValidID(user) {
		return nil, ErrInvalid
	}
	return s.queries.Organizations(ctx, user)
}
func auditEvents(ctx context.Context, tx Transaction, events []domain.Event) error {
	for _, v := range events {
		if err := tx.Audit.Record(ctx, AuditRecord{v.OrganizationID, v.ActorID, v.Action, v.TargetID}); err != nil {
			return err
		}
	}
	return nil
}
