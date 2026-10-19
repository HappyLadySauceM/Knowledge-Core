package infrastructure

import (
	"context"
	"errors"
	"gorm.io/gorm"
)

type importRow struct {
	RunID, ArtifactID string `gorm:"primaryKey"`
	AssetID           string
}

func (importRow) TableName() string { return "execution_imports" }
func (s *Store) ImportedAsset(ctx context.Context, run, artifact string) (string, error) {
	var r importRow
	e := s.db.WithContext(ctx).Where("run_id=? AND artifact_id=?", run, artifact).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return "", nil
	}
	return r.AssetID, e
}
func (s *Store) InsertImport(ctx context.Context, run, artifact, asset string) error {
	return s.db.WithContext(ctx).Create(&importRow{RunID: run, ArtifactID: artifact, AssetID: asset}).Error
}
