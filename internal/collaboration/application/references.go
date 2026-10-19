package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"strings"
)

// ReadReference keeps private group names and hidden message identities out of consumer lists.
// ReadReference 防止消费方引用列表泄露私群名称及隐藏消息的身份。
func ReadReference(ctx context.Context, tx Transaction, r contracts.ReferenceRequest) (contracts.ReferenceInfo, error) {
	if _, e := member(ctx, tx, r.OrganizationID, r.ActorID); e != nil {
		return contracts.ReferenceInfo{}, e
	}
	if e := tx.Store.LockAccess(ctx, r.OrganizationID, false); e != nil {
		return contracts.ReferenceInfo{}, e
	}
	g, e := tx.Store.Group(ctx, r.OrganizationID, r.GroupID, false)
	if e != nil || !g.CanRead(r.ActorID) {
		return contracts.ReferenceInfo{}, nil
	}
	if r.Slot == "pinned" {
		refs, e := tx.Store.GroupReferences(ctx, r.OrganizationID, r.GroupID)
		if e != nil {
			return contracts.ReferenceInfo{}, e
		}
		if _, _, e = resources(ctx, tx, r.OrganizationID, r.ActorID, "", refs); e != nil {
			return contracts.ReferenceInfo{}, nil
		}
		return contracts.ReferenceInfo{Readable: true, Title: g.Snapshot().Name}, nil
	}
	if !strings.HasPrefix(r.Slot, "message:") {
		return contracts.ReferenceInfo{}, nil
	}
	m, e := tx.Store.Message(ctx, r.OrganizationID, r.GroupID, strings.TrimPrefix(r.Slot, "message:"))
	if e != nil {
		return contracts.ReferenceInfo{}, nil
	}
	v := m.Snapshot()
	for _, id := range v.SourceGroups {
		source, e := tx.Store.Group(ctx, r.OrganizationID, id, false)
		if e != nil || !source.CanRead(r.ActorID) {
			return contracts.ReferenceInfo{}, nil
		}
	}
	if _, _, e = resources(ctx, tx, r.OrganizationID, r.ActorID, v.Body, referenceViews(v.References)); e != nil {
		return contracts.ReferenceInfo{}, nil
	}
	return contracts.ReferenceInfo{Readable: true, Title: g.Snapshot().Name}, nil
}
