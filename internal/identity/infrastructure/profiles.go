package infrastructure

import (
	"context"
	"encoding/json"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	"gorm.io/gorm"
	"strings"
	"time"
)

type readerRow struct {
	ID, Username, DisplayName, Email, Status, AvatarData, ProfileData string
	ProfileVersion                                                    int64
	CreatedAt                                                         time.Time
	LastLogin                                                         *time.Time
}

func (r readerRow) reader() app.Reader {
	return app.Reader{ID: r.ID, Username: r.Username, DisplayName: r.DisplayName, Email: r.Email, Status: r.Status, Avatar: r.AvatarData, CreatedAt: r.CreatedAt, LastLogin: r.LastLogin, Version: r.ProfileVersion}
}
func readerRows(db *gorm.DB) *gorm.DB {
	return db.Joins("LEFT JOIN sessions AS recent ON recent.id=(SELECT s.id FROM sessions s WHERE s.user_id=users.id ORDER BY s.created_at DESC LIMIT 1)").Select("users.id,users.username,users.display_name,users.email,users.status,users.created_at,users.avatar_data,users.profile_version,recent.created_at AS last_login")
}
func (s *Store) ListReaders(ctx context.Context, q, status string, oldest bool, offset int) (app.Readers, error) {
	out := app.Readers{Rows: []app.Reader{}}
	base := func() *gorm.DB {
		return s.db.WithContext(ctx).Table("users").Where("users.reader_registration=?", true)
	}
	var counts struct{ Registered, Disabled int64 }
	if err := base().Select("COUNT(*) AS registered, COUNT(CASE WHEN status = ? THEN 1 END) AS disabled", "disabled").Scan(&counts).Error; err != nil {
		return out, err
	}
	out.Registered, out.Disabled = counts.Registered, counts.Disabled
	db := base()
	if status != "" {
		db = db.Where("users.status=?", status)
	}
	if q != "" {
		key := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q)) + "%"
		db = db.Where("(lower(users.username) LIKE ? ESCAPE '!' OR lower(users.email) LIKE ? ESCAPE '!' OR lower(users.display_name) LIKE ? ESCAPE '!')", key, key, key)
	}
	if q == "" && status == "" {
		out.Total = out.Registered
	} else if err := db.Count(&out.Total).Error; err != nil {
		return out, err
	}
	if oldest {
		db = db.Order("users.created_at,users.id")
	} else {
		db = db.Order("users.created_at DESC,users.id DESC")
	}
	var rows []readerRow
	if err := readerRows(db).Offset(offset).Limit(20).Scan(&rows).Error; err != nil {
		return out, err
	}
	for _, r := range rows {
		out.Rows = append(out.Rows, r.reader())
	}
	return out, nil
}
func (s *Store) Reader(ctx context.Context, id, name string, admin bool) (app.Reader, error) {
	db := s.db.WithContext(ctx).Table("users")
	if id != "" {
		db = db.Where("users.id=?", id)
	} else {
		db = db.Where("users.username=? AND users.status='active'", name)
	}
	if admin {
		db = db.Where("users.reader_registration=?", true)
	}
	var row readerRow
	res := readerRows(db).Select("users.id,users.username,users.display_name,users.email,users.status,users.created_at,users.avatar_data,users.profile_version,users.profile_data,recent.created_at AS last_login").Scan(&row)
	if res.Error != nil {
		return app.Reader{}, res.Error
	}
	if row.ID == "" {
		return app.Reader{}, domain.ErrNotFound
	}
	r := row.reader()
	r.Info = app.Profile{BioVisibility: "private", WebsiteVisibility: "private", Links: []app.Social{}}
	if err := json.Unmarshal([]byte(row.ProfileData), &r.Info); err != nil {
		return app.Reader{}, err
	}
	if r.Info.Links == nil {
		r.Info.Links = []app.Social{}
	}
	return r, nil
}
func (s *Store) SaveProfile(ctx context.Context, r app.Reader) error {
	data, err := json.Marshal(r.Info)
	if err != nil {
		return err
	}
	res := s.db.WithContext(ctx).Table("users").Where("id=? AND profile_version=?", r.ID, r.Version).Updates(map[string]any{"avatar_data": r.Avatar, "profile_data": string(data), "profile_version": r.Version + 1, "updated_at": time.Now().UTC()})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) Authors(ctx context.Context, ids []string) (map[string]app.CommentAuthor, error) {
	out := map[string]app.CommentAuthor{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []struct {
		ID, Username, ProfileData string
		HasAvatar                 bool
	}
	err := s.db.WithContext(ctx).Table("users").Select("id,username,profile_data,avatar_data<>'' AS has_avatar").Where("id IN ? AND status='active' AND username IS NOT NULL", ids).Scan(&rows).Error
	for _, r := range rows {
		var info app.Profile
		if e := json.Unmarshal([]byte(r.ProfileData), &info); e != nil {
			return nil, e
		}
		public := info.VisibleTo(false, false)
		out[r.ID] = app.CommentAuthor{Username: r.Username, HasAvatar: r.HasAvatar, Website: public.Website, WebsiteName: public.WebsiteName}
	}
	return out, err
}
