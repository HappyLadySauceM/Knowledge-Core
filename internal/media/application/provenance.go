package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"sort"
)

func normalizedGroups(groups []string) ([]string, error) {
	if len(groups) > 64 {
		return nil, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range groups {
		if id == "" {
			return nil, ErrInvalid
		}
		seen[id] = true
	}
	if len(seen) > 16 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}
func requireGroups(ctx context.Context, tx Transaction, actor, org string, groups []string) error {
	if len(groups) == 0 {
		return nil
	}
	if tx.Sources == nil {
		return ErrForbidden
	}
	if e := tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: org, ActorID: actor, GroupIDs: groups}); e != nil {
		return ErrForbidden
	}
	return nil
}
func assetSources(ctx context.Context, tx Transaction, actor, org, id string, public bool) ([]string, error) {
	groups, e := tx.Store.SourceGroups(ctx, org, id)
	if e != nil {
		return nil, e
	}
	if len(groups) > 0 {
		if public {
			return nil, ErrNotFound
		}
		if e = requireGroups(ctx, tx, actor, org, groups); e != nil {
			return nil, ErrNotFound
		}
	}
	return groups, nil
}
func assetView(ctx context.Context, tx Transaction, actor string, a AssetView) (AssetView, error) {
	groups, e := assetSources(ctx, tx, actor, a.OrganizationID, a.ID, false)
	if e != nil {
		return AssetView{}, e
	}
	a.SourceGroups = groups
	return a, nil
}

// SourceGroups exposes only authorized source IDs for same-transaction consumer inheritance.
// SourceGroups 仅提供已授权的来源 ID，供同事务消费方继承限制。
func SourceGroups(ctx context.Context, tx Transaction, actor, org string, ids []string) ([]string, error) {
	if len(ids) > 256 {
		return nil, ErrInvalid
	}
	groups := []string{}
	for _, id := range ids {
		if _, e := authorize(ctx, tx, actor, org, id, false); e != nil {
			return nil, e
		}
		values, e := tx.Store.SourceGroups(ctx, org, id)
		if e != nil {
			return nil, e
		}
		groups = append(groups, values...)
		groups, e = normalizedGroups(groups)
		if e != nil {
			return nil, e
		}
	}
	return groups, nil
}
