package infrastructure

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	"gorm.io/gorm"
)

func (s *Store) HumanWindow(ctx context.Context, org, group string, after int64, limit int) ([]domain.Message, error) {
	var rows []messageRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ? AND author_kind = ? AND sequence > ?", org, group, "human", after).Order("sequence ASC").Limit(limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]domain.Message, 0, len(rows))
	for _, r := range rows {
		m, e := decodeMessage(r)
		if e != nil {
			return nil, e
		}
		out = append(out, m)
	}
	return out, nil
}
func (s *Store) LatestHuman(ctx context.Context, org, group string) (domain.Message, bool, error) {
	var row messageRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ? AND author_kind = ?", org, group, "human").Order("sequence DESC").Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Message{}, false, nil
	}
	if e != nil {
		return domain.Message{}, false, e
	}
	v, e := decodeMessage(row)
	return v, e == nil, e
}
