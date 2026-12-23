package application

import (
	"context"
	"errors"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
)

// References omits unreadable consumers rather than exposing private IDs or titles.
// References 省略不可读的消费方，不泄露私有 ID 或标题。
func (s *Service) References(ctx context.Context, actor, org, id string) (rows []ReferenceView, err error) {
	rows = []ReferenceView{}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := authorize(ctx, tx, actor, org, id, false); e != nil {
			return e
		}
		refs, e := tx.Store.References(ctx, id)
		if e != nil {
			return e
		}
		for _, r := range refs {
			if tx.Content == nil {
				return errors.New("content reference reader unavailable")
			}
			info, e := tx.Content.ReadReference(ctx, content.ReferenceRequest{OrganizationID: org, ActorID: actor, Kind: r.Kind, ID: r.ConsumerID, Slot: r.Slot})
			if e != nil {
				return e
			}
			if info.Readable {
				r.Title = info.Title
				rows = append(rows, r)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
