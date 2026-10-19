package application

import (
	"context"
	"errors"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
)

// ReadReference describes a consumer only when the caller may read its current state.
// ReadReference 仅在调用者可读消费方当前状态时提供说明。
func ReadReference(ctx context.Context, tx Transaction, in contracts.ReferenceRequest) (contracts.ReferenceInfo, error) {
	role, err := membership(ctx, tx, in.OrganizationID, in.ActorID)
	if err != nil {
		return contracts.ReferenceInfo{}, err
	}
	if in.Kind == "site" {
		site, e := tx.Articles.Site(ctx)
		return contracts.ReferenceInfo{Readable: e == nil, Title: site.Title}, e
	}
	if in.Kind != "article" {
		return contracts.ReferenceInfo{}, nil
	}
	a, err := tx.Articles.Inspect(ctx, in.OrganizationID, in.ID)
	if errors.Is(err, ErrNotFound) {
		return contracts.ReferenceInfo{}, nil
	}
	if err != nil {
		return contracts.ReferenceInfo{}, err
	}
	if !a.CanAccess(in.ActorID, role, "read") {
		return contracts.ReferenceInfo{}, nil
	}
	groups, e := tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ID, "draft")
	if e != nil {
		return contracts.ReferenceInfo{}, e
	}
	if in.Slot != "" && in.Slot != "draft" {
		extra, e := tx.Articles.SourceGroups(ctx, in.OrganizationID, in.ID, in.Slot)
		if e != nil {
			return contracts.ReferenceInfo{}, e
		}
		groups = append(groups, extra...)
	}
	if tx.Sources != nil {
		if e = tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: in.OrganizationID, ActorID: in.ActorID, GroupIDs: groups}); e != nil {
			return contracts.ReferenceInfo{}, nil
		}
	} else if len(groups) > 0 {
		return contracts.ReferenceInfo{}, ErrForbidden
	}
	return contracts.ReferenceInfo{Readable: true, Title: a.Snapshot().Title}, nil
}
