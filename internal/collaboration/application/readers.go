package application

import (
	"context"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"sort"
)

// GroupReaders exposes a bounded intersection only to a current reader of every requested group.
// GroupReaders 仅向每个目标群的当前读者提供有界人类读者交集；不授予组织角色旁路。
func (s *Service) GroupReaders(ctx context.Context, r contracts.AccessRequest) (out []string, err error) {
	if len(r.GroupIDs) == 0 || len(r.GroupIDs) > 16 {
		return nil, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, r.OrganizationID, r.ActorID); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
			return e
		}
		var readers map[string]bool
		for _, id := range r.GroupIDs {
			g, e := tx.Store.Group(ctx, r.OrganizationID, id, false)
			if e != nil || !g.CanRead(r.ActorID) {
				return ErrForbidden
			}
			current := map[string]bool{}
			for _, p := range g.Snapshot().Participants {
				if p.Kind == "human" {
					current[p.ID] = true
				}
			}
			if readers == nil {
				readers = current
			} else {
				for actor := range readers {
					if !current[actor] {
						delete(readers, actor)
					}
				}
			}
		}
		for actor := range readers {
			out = append(out, actor)
		}
		sort.Strings(out)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
