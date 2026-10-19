package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/media/domain"
	"gorm.io/gorm/clause"
)

type sourceRow struct{ OrganizationID, AssetID, GroupID string }

func (sourceRow) TableName() string { return "media_provenance" }
func (s *Store) SourceGroups(ctx context.Context, org, id string) (out []string, e error) {
	e = s.db.WithContext(ctx).Model(&sourceRow{}).Where("organization_id = ? AND asset_id = ?", org, id).Order("group_id").Limit(17).Pluck("group_id", &out).Error
	if len(out) > 16 {
		return nil, domain.ErrInvalid
	}
	return
}

// AddSources only appends restrictions; replacing bytes cannot erase prior provenance.
// AddSources 仅追加限制；覆盖字节不能抹掉既有来源。
func (s *Store) AddSources(ctx context.Context, org, id string, groups []string) error {
	for _, group := range groups {
		if e := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&sourceRow{OrganizationID: org, AssetID: id, GroupID: group}).Error; e != nil {
			return e
		}
	}
	_, e := s.SourceGroups(ctx, org, id)
	return e
}
