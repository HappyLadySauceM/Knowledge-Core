package infrastructure

import (
	"context"
	"errors"
	"slices"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
)

// BackupObjects pages required live and verified staged generations while the caller holds the offline maintenance barrier.
// BackupObjects 在调用者持有离线维护屏障时分页读取当前及已校验暂存代次；已退休且不可读的垃圾不属于恢复所需对象。
func (s *Store) BackupObjects(ctx context.Context, after string, limit int) ([]contracts.BackupObject, error) {
	if limit < 1 || limit > 1000 {
		return nil, errors.New("invalid backup inventory page size")
	}
	var assets []assetRow
	if err := s.db.WithContext(ctx).Where("object_key > ?", after).Order("object_key").Limit(limit).Find(&assets).Error; err != nil {
		return nil, err
	}
	var uploads []uploadRow
	if err := s.db.WithContext(ctx).Where("object_key > ? AND state = ? AND digest <> ''", after, "writing").Order("object_key").Limit(limit).Find(&uploads).Error; err != nil {
		return nil, err
	}
	out := make([]contracts.BackupObject, 0, len(assets)+len(uploads))
	for _, a := range assets {
		out = append(out, contracts.BackupObject{Key: a.ObjectKey, Digest: a.Digest, Size: a.Size, AssetID: a.ID, Generation: a.Generation})
	}
	for _, u := range uploads {
		out = append(out, contracts.BackupObject{Key: u.ObjectKey, Digest: u.Digest, Size: u.Size, AssetID: u.AssetID, Generation: u.ExpectedGeneration + 1, UploadID: u.ID})
	}
	slices.SortFunc(out, func(a, b contracts.BackupObject) int {
		if a.Key < b.Key {
			return -1
		}
		if a.Key > b.Key {
			return 1
		}
		return 0
	})
	for n := 1; n < len(out); n++ {
		if out[n].Key == out[n-1].Key {
			return nil, errors.New("duplicate backup byte generation")
		}
	}
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
