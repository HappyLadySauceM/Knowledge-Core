package infrastructure

import "context"

// DomainHasKnowledge includes disabled and hidden entries; unreadable facts cannot be mistaken for an empty baseline.
// DomainHasKnowledge 包括停用及隐藏记录，不能将不可读事实误认为空基线。
func (s *Store) DomainHasKnowledge(ctx context.Context, organization, id string) (bool, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&entryRow{}).Where("organization_id = ? AND domain_id = ?", organization, id).Count(&count).Error
	return count > 0, err
}
