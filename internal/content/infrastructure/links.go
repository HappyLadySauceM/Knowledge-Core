package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type friendRow application.FriendLink

func (friendRow) TableName() string { return "content_friend_links" }

func (s *Store) friends(ctx context.Context) *gorm.DB {
	return s.db.WithContext(ctx).Model(&friendRow{})
}
func (s *Store) FriendLinks(ctx context.Context, status string) ([]application.FriendLink, error) {
	rows := []application.FriendLink{}
	q := s.friends(ctx)
	if status != "" {
		q = q.Where("status=?", status)
	}
	err := q.Order("priority DESC,created_at DESC,id").Find(&rows).Error
	return rows, err
}
func (s *Store) Friend(ctx context.Context, id string) (application.FriendLink, error) {
	var v application.FriendLink
	err := s.friends(ctx).Where("id=?", id).Take(&v).Error
	return v, translate(err)
}
func linkResult(r *gorm.DB) error {
	if r.Error != nil {
		return translate(r.Error)
	}
	if r.RowsAffected != 1 {
		return application.ErrConflict
	}
	return nil
}
func (s *Store) CreateFriend(ctx context.Context, v application.FriendLink) error {
	return linkResult(s.friends(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create((*friendRow)(&v)))
}
func (s *Store) UpdateFriend(ctx context.Context, v application.FriendLink) error {
	return linkResult(s.friends(ctx).Where("id=? AND version=?", v.ID, v.Version-1).Select("name", "url", "description", "avatar", "category", "priority", "status", "version").Updates((*friendRow)(&v)))
}
func (s *Store) DeleteFriend(ctx context.Context, id string, version int64) error {
	return linkResult(s.friends(ctx).Where("id=? AND version=?", id, version).Delete(&friendRow{}))
}
