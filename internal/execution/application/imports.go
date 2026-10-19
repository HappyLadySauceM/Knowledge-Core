package application

import (
	"context"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"time"
)

func importSource(ctx context.Context, tx Transaction, q Query, artifactID string) (RunRecord, Artifact, string, error) {
	r, e := tx.Store.Run(ctx, q.OrganizationID, q.ID)
	if e != nil {
		return r, Artifact{}, "", e
	}
	tq := q
	tq.ID = r.Run.Snapshot().TaskID
	t, e := taskAccess(ctx, tx, tq)
	if e != nil {
		return r, Artifact{}, "", e
	}
	d := t.Snapshot().Delegation
	if r.Run.Snapshot().Status != "succeeded" || d.Kind != "attachment" || d.Action != "generate" {
		return r, Artifact{}, "", ErrInvalid
	}
	if e = checkRun(ctx, tx, r); e != nil {
		return r, Artifact{}, "", e
	}
	if e = validateRun(ctx, tx, r, q.ActorID); e != nil {
		return r, Artifact{}, "", e
	}
	artifacts, e := tx.Store.Artifacts(ctx, q.ID)
	if e != nil {
		return r, Artifact{}, "", e
	}
	for _, a := range artifacts {
		if a.ID == artifactID && a.Name == "mutate_asset" {
			id, e := tx.Store.ImportedAsset(ctx, q.ID, a.ID)
			return r, a, id, e
		}
	}
	return r, Artifact{}, "", ErrNotFound
}

// ImportAttachment requires a separate human action and atomically registers its result once.
// ImportAttachment 要求单独的人类操作，并原子地仅登记一次导入结果。
func (s *Service) ImportAttachment(ctx context.Context, q Query, artifactID string) (out media.Asset, err error) {
	var source Artifact
	var snapshot Snapshot
	var existing string
	err = s.work.Within(ctx, func(tx Transaction) error {
		r, a, id, e := importSource(ctx, tx, q, artifactID)
		source = a
		snapshot = r.Snapshot
		existing = id
		if e != nil {
			return e
		}
		if id != "" {
			out, e = tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: id})
		}
		return e
	})
	if err != nil || existing != "" {
		return out, err
	}
	a, e := decodeArguments(source.Arguments)
	if e != nil || a.Name == nil || a.Text == nil {
		return out, ErrInvalid
	}
	groups, e := snapshotSources(snapshot)
	if e != nil {
		return out, e
	}
	staged, e := s.stager.PrepareAsset(ctx, media.StageRequest{SourceGroups: groups, ActorID: snapshot.Runtime.InitiatorID, OrganizationID: q.OrganizationID, Name: *a.Name, Text: a.Text})
	if e != nil {
		return out, e
	}
	defer func() {
		if staged.UploadID != "" {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
			_ = s.stager.DiscardAsset(cleanup, snapshot.Runtime.InitiatorID, q.OrganizationID, staged.UploadID)
		}
	}()
	committed := false
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		r, current, id, e := importSource(ctx, tx, q, artifactID)
		if e != nil {
			return e
		}
		if id != "" {
			out, e = tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: id})
			return e
		}
		if current.ArgumentsHash != source.ArgumentsHash {
			return ErrConflict
		}
		out, e = tx.Assets.MutateAsset(ctx, media.AssetMutation{ActorID: r.Snapshot.Runtime.InitiatorID, OrganizationID: q.OrganizationID, Action: "commit", UploadID: staged.UploadID})
		if e != nil {
			return e
		}
		if e = tx.Store.InsertImport(ctx, q.ID, artifactID, out.ID); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, q.OrganizationID, q.ActorID, "execution.attachment.import", q.ID); e != nil {
			return e
		}
		committed = true
		return nil
	})
	if err != nil {
		return media.Asset{}, err
	}
	if committed {
		staged.UploadID = ""
	}
	return out, nil
}
