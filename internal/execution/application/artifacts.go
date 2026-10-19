package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
)

// captureArtifact persists bounded generated arguments before business CAS, so conflicts do not destroy work.
// captureArtifact 在业务 CAS 前持久保存有界生成参数，避免冲突销毁产物。
func (t *toolExecutor) captureArtifact(ctx context.Context, name, id, hash, raw string, a arguments) error {
	return t.service.work.Within(ctx, func(tx Transaction) error {
		r, ops, e := t.load(ctx, tx)
		if e != nil {
			return e
		}
		d := t.lease.task.Snapshot().Delegation
		if name == "mutate_asset" {
			if e = assetScopeForArtifact(d, a, ops, id); e != nil {
				return e
			}
		} else {
			if d.Kind != "document" {
				return ErrForbidden
			}
			if a.ID != "" && !contains(d.Targets, a.ID) && !createdByRun(ops, a.ID) {
				return ErrForbidden
			}
			if a.ID == "" && len(d.Targets) > 0 {
				return ErrForbidden
			}
		}
		artifacts, e := tx.Store.Artifacts(ctx, r.Run.Snapshot().ID)
		if e != nil {
			return e
		}
		size := len(raw)
		for _, artifact := range artifacts {
			if artifact.ID == id {
				if artifact.Name != name || artifact.ArgumentsHash != hash {
					return ErrConflict
				}
				return nil
			}
			size += len(artifact.Arguments)
		}
		if len(artifacts) >= 20 || size > 1<<20 {
			return ErrCapacity
		}
		v := r.Run.Snapshot()
		if e = tx.Store.InsertArtifact(ctx, v.ID, Artifact{ID: id, Name: name, Arguments: raw, ArgumentsHash: hash, CreatedAt: t.service.now().UTC()}); e != nil {
			return e
		}
		return tx.Audit.Record(ctx, v.OrganizationID, r.Snapshot.Runtime.InitiatorID, "execution.artifact.capture", v.ID)
	})
}
func assetScopeForArtifact(d domain.DelegationState, a arguments, ops []Operation, id string) error {
	filtered := make([]Operation, 0, len(ops))
	for _, op := range ops {
		if op.ID != id {
			filtered = append(filtered, op)
		}
	}
	return assetScope(d, a, filtered)
}
