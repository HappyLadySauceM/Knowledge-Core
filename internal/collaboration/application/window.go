package application

import (
	"context"
	"encoding/json"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"slices"
)

func (s *Service) CaptureWindow(ctx context.Context, r contracts.WindowRequest) (out contracts.MessageWindow, err error) {
	if r.After < 0 || r.Limit < 0 || r.Limit > 50 {
		return out, ErrInvalid
	}
	if r.Limit == 0 {
		r.Limit = 50
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, r.OrganizationID, r.ActorID); e != nil {
			return ErrForbidden
		}
		if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
			return e
		}
		// Hold the group row until the caller commits its range; a concurrent send cannot cross the quiet boundary.
		// 群行锁保持到调用者登记范围提交，防止并发发送越过安静窗口判定边界。
		g, e := tx.Store.Group(ctx, r.OrganizationID, r.GroupID, true)
		if e != nil || !g.CanRead(r.ActorID) {
			return ErrNotFound
		}
		out = contracts.MessageWindow{OrganizationID: r.OrganizationID, InitiatorID: r.ActorID, GroupID: r.GroupID, OwnerID: g.Snapshot().OwnerID, After: r.After, Through: r.After, Messages: []contracts.WindowMessage{}, SourceGroups: []string{r.GroupID}, AssetIDs: []string{}}
		latest, found, e := tx.Store.LatestHuman(ctx, r.OrganizationID, r.GroupID)
		if e != nil {
			return e
		}
		if found {
			v := latest.Snapshot()
			out.HeadAt = v.CreatedAt
			out.HeadSequence = v.Sequence
		}
		if r.After > out.HeadSequence {
			return ErrInvalid
		}
		if r.HeadOnly {
			return nil
		}
		rows, e := tx.Store.HumanWindow(ctx, r.OrganizationID, r.GroupID, r.After, r.Limit+1)
		if e != nil {
			return e
		}
		if len(rows) > r.Limit {
			out.HasMore = true
			rows = rows[:r.Limit]
		}
		for _, m := range rows {
			v := m.Snapshot()
			source, e := CaptureMessageSource(ctx, tx, contracts.MessageSourceOrigin{OrganizationID: r.OrganizationID, GroupID: r.GroupID, MessageID: v.ID}, r.ActorID)
			if e != nil {
				return e
			}
			item := contracts.WindowMessage{ID: v.ID, Body: v.Body, Sequence: v.Sequence, CreatedAt: v.CreatedAt, Source: source}
			trial := append(slices.Clone(out.Messages), item)
			body, e := json.Marshal(trial)
			if e != nil {
				return e
			}
			if len(body) > 256<<10 {
				if len(out.Messages) == 0 {
					return ErrInvalid
				}
				out.HasMore = true
				break
			}
			out.Messages = trial
			out.Through = v.Sequence
			out.SourceGroups = append(out.SourceGroups, source.SourceGroups...)
			out.AssetIDs = append(out.AssetIDs, source.AssetIDs...)
		}
		slices.Sort(out.SourceGroups)
		out.SourceGroups = slices.Compact(out.SourceGroups)
		slices.Sort(out.AssetIDs)
		out.AssetIDs = slices.Compact(out.AssetIDs)
		if len(out.SourceGroups) > 16 || len(out.AssetIDs) > 256 {
			return ErrInvalid
		}
		return nil
	})
	if err != nil {
		return contracts.MessageWindow{}, err
	}
	return
}
func (s *Service) CheckWindow(ctx context.Context, w contracts.MessageWindow, actor string) error {
	if w.OrganizationID == "" || w.GroupID == "" || w.InitiatorID == "" || w.After < 0 || len(w.Messages) < 1 || len(w.Messages) > 50 || w.Through <= w.After || len(w.SourceGroups) > 16 || len(w.AssetIDs) > 256 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		previous := w.After
		for _, item := range w.Messages {
			if item.Sequence <= previous || item.Source.Origin.OrganizationID != w.OrganizationID || item.Source.Origin.GroupID != w.GroupID || item.Source.Origin.MessageID != item.ID {
				return ErrInvalid
			}
			m, e := messageSource(ctx, tx, item.Source.Origin, actor)
			if e != nil {
				return e
			}
			current := m.Snapshot()
			if current.AuthorKind != "human" || current.Sequence != item.Sequence || current.Body != item.Body || !current.CreatedAt.Equal(item.CreatedAt) {
				return ErrConflict
			}
			if e = CheckMessageSource(ctx, tx, item.Source, actor); e != nil {
				return e
			}
			for _, g := range item.Source.SourceGroups {
				if !slices.Contains(w.SourceGroups, g) {
					return ErrInvalid
				}
			}
			for _, id := range item.Source.AssetIDs {
				if !slices.Contains(w.AssetIDs, id) {
					return ErrInvalid
				}
			}
			previous = item.Sequence
		}
		if previous != w.Through {
			return ErrInvalid
		}
		return nil
	})
}
