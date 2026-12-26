package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type friendRow struct {
	ID          string
	Name        string
	URL         string
	Avatar      string
	Description string
	Category    string
	Priority    int
	Status      string
	Version     int64
	CreatedAt   time.Time
}

func friendRecord(v application.FriendLink) friendRow {
	return friendRow{ID: v.ID, Name: v.Name, URL: v.URL, Avatar: v.Avatar, Description: v.Description, Category: v.Category, Priority: v.Priority, Status: v.Status, Version: v.Version, CreatedAt: v.CreatedAt}
}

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
	row := friendRecord(v)
	return linkResult(s.friends(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
}
func (s *Store) UpdateFriend(ctx context.Context, v application.FriendLink) error {
	row := friendRecord(v)
	return linkResult(s.friends(ctx).Where("id=? AND version=?", v.ID, v.Version-1).Select("name", "url", "description", "avatar", "category", "priority", "status", "version").Updates(&row))
}
func (s *Store) DeleteFriend(ctx context.Context, id string, version int64) error {
	return linkResult(s.friends(ctx).Where("id=? AND version=?", id, version).Delete(&friendRow{}))
}
