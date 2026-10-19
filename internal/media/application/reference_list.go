package application

import (
	"context"
	"errors"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"sort"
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
		// Catalog guards precede Article locks held by knowledge source checks.
		// 知识来源检查可能持有 Article 锁，先取得其目录屏障。
		sort.SliceStable(refs, func(i, j int) bool {
			priority := func(kind string) int {
				if kind == "knowledge" || kind == "skill" || kind == "knowledge-candidate" {
					return 0
				}
				return 1
			}
			return priority(refs[i].Kind) < priority(refs[j].Kind)
		})
		for _, r := range refs {
			if r.Kind == "knowledge" || r.Kind == "skill" || r.Kind == "knowledge-candidate" {
				if tx.Knowledge == nil {
					return errors.New("knowledge reference reader unavailable")
				}
				info, e := tx.Knowledge.ReadReference(ctx, knowledge.ReferenceRequest{OrganizationID: org, ActorID: actor, Kind: r.Kind, ID: r.ConsumerID})
				if e != nil {
					return e
				}
				if info.Readable {
					r.Title = info.Title
					rows = append(rows, r)
				}
				continue
			}
			if r.Kind == "group" {
				if tx.Groups == nil {
					return errors.New("group reference reader unavailable")
				}
				info, e := tx.Groups.ReadReference(ctx, collaboration.ReferenceRequest{OrganizationID: org, ActorID: actor, GroupID: r.ConsumerID, Slot: r.Slot})
				if e != nil {
					return e
				}
				if info.Readable {
					r.Title = info.Title
					rows = append(rows, r)
				}
				continue
			}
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
