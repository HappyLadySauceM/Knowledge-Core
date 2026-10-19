package application

import (
	"context"
	"errors"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
)

// duplicateBase resolves only exact conclusions in the same domain and current readable scope.
// duplicateBase 仅在同领域及当前可读范围内关联精确重复结论，不进行语义猜测或泄露隐藏目标。
func duplicateBase(ctx context.Context, tx Transaction, org, actor, domainID string, body domain.ContentState) (domain.BaseState, bool, error) {
	if domainID == "" {
		return domain.BaseState{}, false, nil
	}
	groups, err := tx.Sources.ReadableGroups(ctx, org, actor)
	if err != nil {
		return domain.BaseState{}, false, err
	}
	// Bound the fallback catalog walk; exhaustion fails closed rather than creating a possible duplicate.
	// 有界遍历现有目录；达到上限时拒绝继续，不以漏查为由另建可能重复的知识。
	for offset := 0; offset < 10000; offset += 100 {
		if err = ctx.Err(); err != nil {
			return domain.BaseState{}, false, err
		}
		entries, err := tx.Store.Entries(ctx, Query{OrganizationID: org, ActorID: actor, DomainID: domainID, Status: "active", ReadableGroups: groups, Offset: offset, Limit: 100})
		if err != nil {
			return domain.BaseState{}, false, err
		}
		for _, entry := range entries {
			state := entry.Snapshot()
			version, err := tx.Store.Version(ctx, org, state.ID, state.Revision)
			if err != nil {
				return domain.BaseState{}, false, err
			}
			if !domain.SameConclusion(body, version.Snapshot().Content) {
				continue
			}
			if _, _, _, err = entryAccess(ctx, tx, org, actor, state.ID); errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
				continue
			}
			if err != nil {
				return domain.BaseState{}, false, err
			}
			base, _, err := bases(ctx, tx, org, actor, domainID, state.ID, "")
			return base, err == nil, err
		}
		if len(entries) < 100 {
			return domain.BaseState{}, false, nil
		}
	}
	return domain.BaseState{}, false, ErrUnavailable
}
