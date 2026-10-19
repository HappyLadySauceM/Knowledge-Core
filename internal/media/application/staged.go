package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	"io"
	"time"
)

// CommitUpload may use an explicitly bound caller transaction so fencing, metadata and operation results commit together.
// CommitUpload 可使用显式绑定的调用方事务，使 fencing、元数据及操作结果共同提交。
func (s *Service) CommitUpload(ctx context.Context, actor, organization, id string) (result AssetView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, actor, organization); e != nil {
			return e
		}
		if e := tx.Store.LockPool(ctx, organization); e != nil {
			return e
		}
		u, e := tx.Store.Upload(ctx, organization, actor, id)
		if e != nil {
			return e
		}
		if u.State != "writing" || u.ObjectInfo.Digest == "" || !time.Now().Before(u.ExpiresAt) {
			return ErrConflict
		}
		if e = requireGroups(ctx, tx, actor, organization, u.SourceGroups); e != nil {
			return e
		}
		info := u.ObjectInfo
		if info.Size != u.Size {
			return ErrInvalid
		}
		state := domain.AssetState{ID: u.AssetID, OrganizationID: organization, OwnerID: actor, Name: u.Name, MIME: info.MIME, Kind: info.Kind, Visibility: "private", ObjectKey: u.ObjectKey, Digest: info.Digest, Size: info.Size, Generation: 1}
		var oldSize int64
		if u.ExpectedGeneration > 0 {
			old, e := authorize(ctx, tx, actor, organization, u.AssetID, true)
			if e != nil {
				return e
			}
			if e = old.CheckReplacement(u.ExpectedGeneration, u.ConfirmPublicReplacement); e != nil {
				return e
			}
			before := old.Snapshot()
			state.OwnerID = before.OwnerID
			state.Visibility = before.Visibility
			state.Generation = before.Generation + 1
			oldSize = before.Size
			if before.Visibility == "public" && before.Kind != info.Kind {
				return ErrInvalid
			}
		}
		if state.Visibility == "public" && len(u.SourceGroups) > 0 {
			return ErrForbidden
		}
		a, e := domain.New(state)
		if e != nil {
			return e
		}
		if e = tx.Store.Finish(ctx, u, a, oldSize); e != nil {
			return e
		}
		if e = tx.Store.AddSources(ctx, organization, u.AssetID, u.SourceGroups); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, organization, actor, "media.upload", u.AssetID); e != nil {
			return e
		}
		result, e = assetView(ctx, tx, actor, view(a))
		if e != nil {
			return e
		}
		return nil
	})
	if err != nil {
		return AssetView{}, err
	}
	return
}
func (s *Service) UploadBytes(ctx context.Context, actor, organization, id string, body io.Reader) (AssetView, error) {
	if _, e := s.StageUpload(ctx, actor, organization, id, body); e != nil {
		return AssetView{}, e
	}
	result, e := s.CommitUpload(ctx, actor, organization, id)
	if e != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = s.CancelUpload(cleanup, actor, organization, id)
	}
	return result, e
}
