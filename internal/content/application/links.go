package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
	"time"
	"unicode/utf8"
)

type FriendInput struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Avatar      string `json:"avatar,omitempty"`
	Description string `json:"description,omitempty"`
}
type FriendLink struct {
	ID string `json:"id"`
	FriendInput
	Category  string    `json:"category"`
	Priority  int       `json:"priority"`
	Status    string    `json:"status"`
	Version   int64     `json:"version"`
	CreatedAt time.Time `json:"created_at"`
}
type FriendPatch struct {
	Version     int64   `json:"version"`
	Name        *string `json:"name,omitempty"`
	URL         *string `json:"url,omitempty"`
	Avatar      *string `json:"avatar,omitempty"`
	Description *string `json:"description,omitempty"`
	Category    *string `json:"category,omitempty"`
	Priority    *int    `json:"priority,omitempty"`
	Status      *string `json:"status,omitempty"`
}

func (v *FriendLink) validate() error {
	v.Name = strings.TrimSpace(v.Name)
	v.URL = domain.FriendURL(v.URL)
	v.Description = strings.TrimSpace(v.Description)
	v.Category = strings.TrimSpace(v.Category)
	v.Avatar = strings.TrimSpace(v.Avatar)
	if v.URL == "" || v.Name == "" || utf8.RuneCountInString(v.Name) > 60 ||
		utf8.RuneCountInString(v.Description) > 240 ||
		utf8.RuneCountInString(v.Category) > 30 ||
		v.Priority < 0 || v.Priority > 9999 || (v.Avatar != "" && domain.FriendURL(v.Avatar) == "") {
		return ErrInvalid
	}
	return nil
}

// FriendLinks treats an empty filter as all statuses for moderation. Public readers must request approved.
// FriendLinks 空筛选条件返回全部审核状态，公开入口必须指定 approved。
func (s *Service) FriendLinks(ctx context.Context, status string) ([]FriendLink, error) {
	switch status {
	case "", "approved", "pending", "rejected", "paused":
		return s.public.FriendLinks(ctx, status)
	}
	return nil, ErrInvalid
}

// AddFriend never trusts client-supplied publication state.
// AddFriend 根据提交入口决定初始状态，访客提交必须待审。
func (s *Service) AddFriend(ctx context.Context, in FriendInput, category string, priority int, visitor bool) (FriendLink, error) {
	v := FriendLink{FriendInput: in, Category: category, Priority: priority, Version: 1, CreatedAt: time.Now().UTC(), Status: "approved"}
	if visitor {
		v.Status = "pending"
		v.Category = ""
		v.Priority = 0
	}
	if err := v.validate(); err != nil {
		return FriendLink{}, err
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return FriendLink{}, err
	}
	v.ID = id
	return v, s.public.CreateFriend(ctx, v)
}

// EditFriend checks the supplied version again at write time to avoid overwriting a concurrent review.
// EditFriend 在落库时再次检查版本，避免覆盖其他审核操作。
func (s *Service) EditFriend(ctx context.Context, id string, p FriendPatch) (FriendLink, error) {
	if !domain.ValidArticleID(id) || p.Version < 1 {
		return FriendLink{}, ErrInvalid
	}
	v, err := s.public.Friend(ctx, id)
	if err != nil {
		return FriendLink{}, err
	}
	if v.Version != p.Version {
		return FriendLink{}, ErrConflict
	}
	if p.Status != nil {
		if !domain.CanModerateLink(v.Status, *p.Status) {
			return FriendLink{}, ErrInvalid
		}
		v.Status = *p.Status
	}
	if p.Name != nil {
		v.Name = *p.Name
	}
	if p.URL != nil {
		v.URL = *p.URL
	}
	if p.Description != nil {
		v.Description = *p.Description
	}
	if p.Avatar != nil {
		v.Avatar = *p.Avatar
	}
	if p.Category != nil {
		v.Category = *p.Category
	}
	if p.Priority != nil {
		v.Priority = *p.Priority
	}
	if err = v.validate(); err != nil {
		return FriendLink{}, err
	}
	v.Version++
	return v, s.public.UpdateFriend(ctx, v)
}

// DeleteFriend permanently removes only the version reviewed by the caller.
// DeleteFriend 仅永久删除调用方已查看的版本。
func (s *Service) DeleteFriend(ctx context.Context, id string, version int64) error {
	if !domain.ValidArticleID(id) || version < 1 {
		return ErrInvalid
	}
	return s.public.DeleteFriend(ctx, id, version)
}
