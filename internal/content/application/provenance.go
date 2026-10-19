package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"sort"
)

func requireGroups(ctx context.Context, tx Transaction, org, actor string, groups []string) error {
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
func sourceUnion(values ...[]string) ([]string, error) {
	seen := map[string]bool{}
	for _, ids := range values {
		for _, id := range ids {
			if id == "" {
				return nil, ErrInvalid
			}
			seen[id] = true
			if len(seen) > 16 {
				return nil, ErrInvalid
			}
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}
func addSources(ctx context.Context, tx Transaction, org, actor, id, slot string, groups []string) error {
	if e := requireGroups(ctx, tx, org, actor, groups); e != nil {
		return e
	}
	return tx.Articles.AddSources(ctx, org, id, slot, groups)
}
func checkSources(ctx context.Context, tx Transaction, org, actor, id, slot string) error {
	groups, e := tx.Articles.SourceGroups(ctx, org, id, slot)
	if e != nil {
		return e
	}
	if e = requireGroups(ctx, tx, org, actor, groups); e != nil {
		return ErrNotFound
	}
	return nil
}
func inheritedSources(ctx context.Context, tx Transaction, org, actor, id, body string, extra []string) ([]string, error) {
	old, e := tx.Articles.SourceGroups(ctx, org, id, "draft")
	if e != nil {
		return nil, e
	}
	assets, e := tx.Media.SourceGroups(ctx, org, actor, media.IDs(body))
	if e != nil {
		return nil, e
	}
	groups, e := sourceUnion(old, assets, extra)
	if e != nil {
		return nil, e
	}
	if e = requireGroups(ctx, tx, org, actor, groups); e != nil {
		return nil, e
	}
	return groups, nil
}
func readableGroups(ctx context.Context, tx Transaction, org, actor string) ([]string, error) {
	if tx.Sources == nil {
		return nil, nil
	}
	return tx.Sources.ReadableGroups(ctx, org, actor)
}
