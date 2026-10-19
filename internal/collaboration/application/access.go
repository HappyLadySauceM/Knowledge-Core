package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

type Service struct{ work UnitOfWork }

func New(work UnitOfWork) *Service { return &Service{work: work} }
func member(ctx context.Context, tx Transaction, org, actor string) (string, error) {
	v, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: org, UserID: actor})
	if e != nil {
		return "", ErrForbidden
	}
	return v.Role, nil
}

// CheckGroups holds a shared authorization barrier until the consumer's transaction finishes.
// CheckGroups 将共享授权屏障持有到消费方事务结束。
func (s *Service) CheckGroups(ctx context.Context, r contracts.AccessRequest) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, r.OrganizationID, r.ActorID); e != nil {
			return e
		}
		if len(r.GroupIDs) > 16 {
			return ErrInvalid
		}
		if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
			return e
		}
		seen := map[string]bool{}
		for _, id := range r.GroupIDs {
			if seen[id] {
				continue
			}
			seen[id] = true
			g, e := tx.Store.Group(ctx, r.OrganizationID, id, false)
			if e != nil || !g.CanRead(r.ActorID) {
				return ErrForbidden
			}
		}
		return nil
	})
}
func (s *Service) ReadableGroups(ctx context.Context, org, actor string) (out []string, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, org, actor); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, org, false); e != nil {
			return e
		}
		var e error
		out, e = tx.Store.ReadableGroups(ctx, org, actor)
		return e
	})
	if err != nil {
		out = nil
	}
	return
}
func page(q *Query) error {
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 || q.Before < 0 || len(q.Search) > 200 {
		return ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	return nil
}
func groupView(ctx context.Context, tx Transaction, gid, org, actor string) (GroupView, error) {
	g, e := tx.Store.Group(ctx, org, gid, false)
	if e != nil {
		return GroupView{}, e
	}
	if !g.CanRead(actor) {
		return GroupView{}, ErrNotFound
	}
	v := g.Snapshot()
	last, e := tx.Store.LastSequence(ctx, org, gid)
	if e != nil {
		return GroupView{}, e
	}
	read, e := tx.Store.ReadSequence(ctx, org, gid, actor)
	if e != nil {
		return GroupView{}, e
	}
	refs, e := readableGroupReferences(ctx, tx, org, actor, gid)
	return GroupView{References: refs, ID: v.ID, OrganizationID: v.OrganizationID, OwnerID: v.OwnerID, Name: v.Name, Avatar: v.Avatar, Announcement: v.Announcement, Participants: participantViews(v.Participants), Version: v.Version, LastSequence: last, ReadSequence: read}, e
}
func (s *Service) Group(ctx context.Context, q Query) (out GroupView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, q.OrganizationID, q.ActorID); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, q.OrganizationID, false); e != nil {
			return e
		}
		var e error
		out, e = groupView(ctx, tx, q.GroupID, q.OrganizationID, q.ActorID)
		return e
	})
	if err != nil {
		out = GroupView{}
	}
	return
}
func (s *Service) Groups(ctx context.Context, q Query) (out []GroupView, err error) {
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, q.OrganizationID, q.ActorID); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, q.OrganizationID, false); e != nil {
			return e
		}
		var e error
		out, e = tx.Store.Groups(ctx, q)
		return e
	})
	if err != nil {
		out = nil
	}
	return
}
func (s *Service) Messages(ctx context.Context, q Query) (out []MessageView, err error) {
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, q.OrganizationID, q.ActorID); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, q.OrganizationID, false); e != nil {
			return e
		}
		g, e := tx.Store.Group(ctx, q.OrganizationID, q.GroupID, false)
		if e != nil || !g.CanRead(q.ActorID) {
			return ErrNotFound
		}
		rows, e := tx.Store.Messages(ctx, q)
		if e != nil {
			return e
		}
		out = make([]MessageView, 0, len(rows))
		for _, m := range rows {
			v := m.Snapshot()
			// Messages whose sources or resources are unreadable to the reader are
			// skipped silently; a failure never reveals which reference is the cause.
			// 读者不可读其来源或资源的消息被静默跳过；失败不揭示具体引用。
			skipped := false
			for _, id := range v.SourceGroups {
				source, e := tx.Store.Group(ctx, q.OrganizationID, id, false)
				if e != nil || !source.CanRead(q.ActorID) {
					skipped = true
					break
				}
			}
			if !skipped {
				if _, _, e := resources(ctx, tx, q.OrganizationID, q.ActorID, v.Body, referenceViews(v.References)); e != nil {
					skipped = true
				}
			}
			if skipped {
				continue
			}
			view := messageView(v)
			view.ReplyRunIDs, e = tx.Store.ReplyRuns(ctx, q.OrganizationID, q.GroupID, v.ID)
			if e != nil {
				return e
			}
			out = append(out, view)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return
}
func (s *Service) MarkRead(ctx context.Context, q Query, sequence int64) error {
	if sequence < 0 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, q.OrganizationID, q.ActorID); e != nil {
			return e
		}
		if e := tx.Store.LockAccess(ctx, q.OrganizationID, false); e != nil {
			return e
		}
		g, e := tx.Store.Group(ctx, q.OrganizationID, q.GroupID, false)
		if e != nil || !g.CanRead(q.ActorID) {
			return ErrNotFound
		}
		last, e := tx.Store.LastSequence(ctx, q.OrganizationID, q.GroupID)
		if e != nil {
			return e
		}
		if sequence > last {
			return ErrInvalid
		}
		return tx.Store.MarkRead(ctx, q.OrganizationID, q.GroupID, q.ActorID, sequence)
	})
}
