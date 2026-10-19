package application

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
)

func ReadReference(ctx context.Context, tx Transaction, r contracts.ReferenceRequest) (out contracts.ReferenceInfo, err error) {
	if _, e := begin(ctx, tx, r.OrganizationID, r.ActorID, false); e != nil {
		return out, e
	}
	switch r.Kind {
	case "knowledge":
		v, _, _, e := entryAccess(ctx, tx, r.OrganizationID, r.ActorID, r.ID)
		err = e
		if e == nil {
			out = contracts.ReferenceInfo{Readable: true, Title: v.Snapshot().Title}
		}
	case "skill":
		v, _, e := skillAccess(ctx, tx, r.OrganizationID, r.ActorID, r.ID)
		err = e
		if e == nil {
			out = contracts.ReferenceInfo{Readable: true, Title: v.Snapshot().Name}
		}
	case "knowledge-candidate":
		_, _, e := candidateAccess(ctx, tx, Query{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: r.ID})
		err = e
		if e == nil {
			out = contracts.ReferenceInfo{Readable: true, Title: "待审核知识候选"}
		}
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrForbidden) {
		return contracts.ReferenceInfo{}, nil
	}
	return
}
