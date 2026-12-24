package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	security "github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
	"time"
)

type Reader struct {
	ID          string     `json:"id"`
	Username    string     `json:"username"`
	Email       string     `json:"email"`
	DisplayName string     `json:"display_name"`
	Status      string     `json:"status"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLogin   *time.Time `json:"last_login"`
	Avatar      string     `json:"avatar"`
	Version     int64      `json:"version"`
	Info        Profile    `json:"info"`
}
type Readers struct {
	Rows       []Reader `json:"rows"`
	Total      int64    `json:"total"`
	Registered int64    `json:"registered"`
	Disabled   int64    `json:"disabled"`
}
type PublicProfile struct {
	Username    string   `json:"username"`
	DisplayName string   `json:"display_name"`
	Avatar      string   `json:"avatar"`
	Bio         string   `json:"bio"`
	Website     string   `json:"website"`
	WebsiteName string   `json:"website_name"`
	Links       []Social `json:"links"`
}
type CommentAuthor struct {
	Username, Website, WebsiteName string
	HasAvatar                      bool
}
type ProfileRepository interface {
	ListReaders(context.Context, string, string, bool, int) (Readers, error)
	Reader(context.Context, string, string, bool) (Reader, error)
	SaveProfile(context.Context, Reader) error
	Authors(context.Context, []string) (map[string]CommentAuthor, error)
}

func (s *Service) Readers(ctx context.Context, q, status string, oldest bool, offset int) (Readers, error) {
	return s.deps.Profiles.ListReaders(ctx, strings.TrimSpace(q), status, oldest, offset)
}
func (s *Service) Reader(ctx context.Context, id string, admin bool) (Reader, error) {
	if !domain.ValidID(id) {
		return Reader{}, ErrNotFound
	}
	r, err := s.deps.Profiles.Reader(ctx, id, "", admin)
	if admin {
		r.Info = r.Info.VisibleTo(false, true)
	}
	return r, err
}
func (s *Service) PublicProfile(ctx context.Context, name, viewer string) (PublicProfile, error) {
	username, err := domain.NormalizeUsername(name)
	if err != nil {
		return PublicProfile{}, ErrNotFound
	}
	r, err := s.deps.Profiles.Reader(ctx, "", username, false)
	if err != nil {
		return PublicProfile{}, err
	}
	p := r.Info.VisibleTo(viewer == r.ID, viewer != "")
	return PublicProfile{Username: r.Username, DisplayName: r.DisplayName, Avatar: r.Avatar, Bio: p.Bio, Website: p.Website, WebsiteName: p.WebsiteName, Links: p.Links}, nil
}
func (s *Service) CommentAuthors(ctx context.Context, ids []string) (map[string]CommentAuthor, error) {
	return s.deps.Profiles.Authors(ctx, ids)
}
func (s *Service) SaveProfile(ctx context.Context, id string, version int64, p *Profile, avatar, name *string) error {
	return s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, e := tx.Accounts.Account(ctx, id, true)
		if e != nil {
			return e
		}
		if !a.CanAuthenticate() {
			return ErrInvalidToken
		}
		r, e := tx.Profiles.Reader(ctx, id, "", false)
		if e != nil {
			return e
		}
		if version != r.Version {
			return ErrConflict
		}
		if name != nil && *name != a.Snapshot().DisplayName {
			if e = a.Rename(*name); e != nil {
				return e
			}
			if e = tx.Accounts.SaveAccount(ctx, a); e != nil {
				return e
			}
		}
		if p != nil {
			if !p.Validate() {
				return ErrInvalidDisplayName
			}
			r.Info = *p
		}
		if avatar != nil {
			r.Avatar = *avatar
		}
		return tx.Profiles.SaveProfile(ctx, r)
	})
}

type ReaderEdit struct {
	Username      string `json:"username"`
	Email         string `json:"email"`
	DisplayName   string `json:"display_name"`
	Version       int64  `json:"version"`
	RemoveAvatar  bool   `json:"remove_avatar"`
	RemoveBio     bool   `json:"remove_bio"`
	RemoveWebsite bool   `json:"remove_website"`
	RemoveLinks   []int  `json:"remove_links"`
}

// ManageReader applies deletion-only moderation to the locked profile, preserving visibility.
// ManageReader 在锁定资料后仅移除违规内容，保留用户的隐私设置。
func (s *Service) ManageReader(ctx context.Context, actor, id, action string, in ReaderEdit) (string, error) {
	if actor == id || !domain.ValidID(id) {
		return "", ErrNotFound
	}
	var link string
	err := s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, e := tx.Accounts.Account(ctx, id, true)
		if e != nil {
			return e
		}
		old := a.Snapshot()
		if !old.ReaderRegistration {
			return ErrNotFound
		}
		r, e := tx.Profiles.Reader(ctx, id, "", true)
		if e != nil {
			return e
		}
		now := time.Now().UTC()
		if action == "reset-password" {
			if !a.CanAuthenticate() {
				return ErrConflict
			}
			raw, e := randomSecret()
			if e != nil {
				return e
			}
			key, e := security.NewID()
			if e != nil {
				return e
			}
			token, e := domain.NewToken(domain.TokenState{ID: domain.TokenID(key), UserID: old.ID, Email: old.Email, Purpose: domain.PasswordReset, Hash: domain.Digest(digest(raw)), ExpiresAt: now.Add(passwordResetTTL).Unix()}, now)
			if e != nil {
				return e
			}
			if e = tx.Tokens.InvalidateTokens(ctx, string(old.ID), domain.PasswordReset, now); e != nil {
				return e
			}
			if e = tx.Tokens.InsertToken(ctx, token); e != nil {
				return e
			}
			link = "/reset-password#token=" + raw
		} else {
			if action == "edit" {
				if in.Version != r.Version {
					return ErrConflict
				}
				if in.RemoveAvatar {
					r.Avatar = ""
				}
				if in.RemoveBio && r.Info.BioVisibility != "private" {
					r.Info.Bio = ""
				}
				if in.RemoveWebsite && r.Info.WebsiteVisibility != "private" {
					r.Info.Website = ""
					r.Info.WebsiteName = ""
				}
				// Removal indices refer only to the links visible in the moderation drawer.
				// 删除序号只对应审核抽屉中可见的链接。
				visible := []int{}
				for i, l := range r.Info.Links {
					if l.Visibility == "members" || l.Visibility == "public" {
						visible = append(visible, i)
					}
				}
				remove := map[int]bool{}
				for _, i := range in.RemoveLinks {
					if i < 0 || i >= len(visible) {
						return ErrConflict
					}
					remove[visible[i]] = true
				}
				links := []Social{}
				for i, l := range r.Info.Links {
					if !remove[i] {
						links = append(links, l)
					}
				}
				r.Info.Links = links
			}
			if e = a.ManageReader(action, in.Username, in.Email, in.DisplayName); e != nil {
				return e
			}
			if a.Snapshot().SecurityVersion != old.SecurityVersion {
				if e = tx.Tokens.InvalidateTokens(ctx, string(old.ID), domain.PasswordReset, now); e != nil {
					return e
				}
			}
			if e = tx.Accounts.SaveAccount(ctx, a); e != nil {
				return e
			}
			if e = tx.Profiles.SaveProfile(ctx, r); e != nil {
				return e
			}
		}
		return tx.Audit.Record(ctx, AuditRecord{ActorID: actor, Action: "identity.reader." + action, TargetID: id})
	})
	if err != nil {
		return "", err
	}
	return link, nil
}

type ProfileUpdate struct {
	DisplayName *string `json:"display_name"`
	Version     int64   `json:"version"`
	Info        Profile `json:"info"`
}
