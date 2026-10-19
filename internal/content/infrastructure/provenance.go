package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type sourceRow struct{ OrganizationID, ArticleID, Slot, GroupID string }

func (sourceRow) TableName() string { return "content_provenance" }
func (s *Store) SourceGroups(ctx context.Context, org, id, slot string) (out []string, e error) {
	e = s.db.WithContext(ctx).Model(&sourceRow{}).Where("organization_id = ? AND article_id = ? AND slot = ?", org, id, slot).Order("group_id").Limit(17).Pluck("group_id", &out).Error
	if len(out) > 16 {
		return nil, domain.ErrInvalid
	}
	return
}
func (s *Store) AddSources(ctx context.Context, org, id, slot string, groups []string) error {
	for _, group := range groups {
		if e := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&sourceRow{OrganizationID: org, ArticleID: id, Slot: slot, GroupID: group}).Error; e != nil {
			return e
		}
	}
	_, e := s.SourceGroups(ctx, org, id, slot)
	return e
}
func (s *Store) sourceFilter(q *gorm.DB, org string, proposal bool, groups []string) *gorm.DB {
	blocked := s.db.Model(&sourceRow{}).Select("1").Where("content_provenance.organization_id = ?", org)
	if proposal {
		blocked = blocked.Where("content_provenance.article_id = content_proposals.article_id AND content_provenance.slot = ('proposal:' || content_proposals.id)")
	} else {
		blocked = blocked.Where("content_provenance.article_id = content_articles.id AND content_provenance.slot = 'draft'")
	}
	if len(groups) > 0 {
		blocked = blocked.Where("group_id NOT IN ?", groups)
	}
	return q.Where("NOT EXISTS (?)", blocked)
}
