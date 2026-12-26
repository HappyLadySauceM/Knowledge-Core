package infrastructure

import (
	"context"
	"encoding/json"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"gorm.io/gorm"
	"time"
)

type setting struct {
	Name    string
	Body    string
	Version int64
}

func (setting) TableName() string { return "identity_settings" }
func (s *Store) LoadSetting(ctx context.Context, k string, out any) (int64, error) {
	var row setting
	e := s.db.WithContext(ctx).Where("name=?", k).Take(&row).Error
	if e == gorm.ErrRecordNotFound {
		return 0, nil
	}
	if e != nil {
		return 0, e
	}
	return row.Version, json.Unmarshal([]byte(row.Body), out)
}
func (s *Store) SaveSetting(ctx context.Context, k string, in any, v int64) error {
	b, e := json.Marshal(in)
	if e != nil {
		return e
	}
	q := s.db.WithContext(ctx)
	row := setting{k, string(b), v + 1}
	if v == 0 {
		return conflict(q.Create(&row).Error)
	}
	r := q.Model(&setting{}).Where("name=? AND version=?", k, v).Updates(&row)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected == 0 {
		return app.ErrConflict
	}
	return nil
}

type eventRow struct {
	ID        string
	UserID    string
	IP        string
	Device    string
	Kind      string
	Level     string
	Detail    string
	Actor     string
	Created   int64
	UntilAt   int64
	SessionID string
	DeviceKey string
}

func (eventRow) TableName() string { return "identity_security_events" }
func (s *Store) RecordEvent(ctx context.Context, v app.SecurityEvent, days int) error {
	row := eventRow(v)
	db := s.db.WithContext(ctx)
	if e := db.Create(&row).Error; e != nil {
		return e
	}
	return db.Where("id IN (?)", db.Model(&eventRow{}).Select("id").Where("created < ? AND until_at <= ?", v.Created-int64(days)*86400, v.Created).Limit(100)).Delete(&eventRow{}).Error
}
func (s *Store) Events(ctx context.Context, f app.EventFilter) ([]app.SecurityEvent, error) {
	q := s.db.WithContext(ctx).Model(&eventRow{})
	if f.User != "" {
		q = q.Where("user_id=?", f.User)
	}
	if f.Active {
		q = q.Where("until_at>?", time.Now().Unix())
	}
	if f.Kind != "" {
		q = q.Where("kind=?", f.Kind)
	}
	if f.IP != "" {
		q = q.Where("ip=?", f.IP)
	}
	if f.Query != "" {
		q = q.Where("ip=? OR user_id=? OR user_id IN (?)", f.Query, f.Query, s.db.Model(&userRow{}).Select("CAST(id AS text)").Where("username=?", f.Query))
	}
	out := []app.SecurityEvent{}
	e := q.Order("created DESC,id DESC").Offset(f.Offset).Limit(50).Find(&out).Error
	return out, e
}
func (s *Store) Overview(ctx context.Context) (map[string]int64, error) {
	now := time.Now().Unix()
	out := map[string]int64{}
	var rows []struct {
		Kind   string
		Total  int64
		Active int64
	}
	e := s.db.WithContext(ctx).Model(&eventRow{}).Select("kind,count(*) AS total,sum(case when until_at>? then 1 else 0 end) AS active", now).Where("created>=? OR until_at>?", now-86400, now).Group("kind").Scan(&rows).Error
	for _, r := range rows {
		out[r.Kind] = r.Total
		if r.Kind == "source" || r.Kind == "manual" {
			out["ips"] += r.Active
		} else {
			out["locks"] += r.Active
		}
	}
	return out, e
}
func (s *Store) Blocked(ctx context.Context, ip string) (int64, error) {
	var end int64
	e := s.db.WithContext(ctx).Model(&eventRow{}).Select("COALESCE(MAX(until_at),0)").Where("kind='manual' AND ip=? AND until_at>?", ip, time.Now().Unix()).Scan(&end).Error
	return end, e
}
func (s *Store) Restriction(ctx context.Context, id string) (app.SecurityEvent, error) {
	var r eventRow
	e := s.db.WithContext(ctx).Where("id=? AND until_at>?", id, time.Now().Unix()).Take(&r).Error
	return app.SecurityEvent(r), missing(e)
}
func (s *Store) Release(ctx context.Context, id, uid string) error {
	q := s.db.WithContext(ctx).Model(&eventRow{}).Where("until_at>?", time.Now().Unix())
	if id != "" {
		q = q.Where("id=?", id)
	} else {
		q = q.Where("user_id=?", uid)
	}
	return q.Update("until_at", 0).Error
}
func (s *Store) SessionEvents(ctx context.Context, ids []string) ([]app.SecurityEvent, error) {
	var out []app.SecurityEvent
	e := s.db.WithContext(ctx).Model(&eventRow{}).Where("session_id IN ?", ids).Order("created DESC").Find(&out).Error
	return out, e
}
func (s *Store) KnownDevice(ctx context.Context, id, key string) (bool, error) {
	var n int64
	e := s.db.WithContext(ctx).Model(&eventRow{}).Where("user_id=? AND device_key=? AND kind='login'", id, key).Count(&n).Error
	return n > 0, e
}
func (s *Store) Affected(ctx context.Context, off, on []string) (int64, error) {
	var n int64
	q := s.db.WithContext(ctx).Table("external_identities").Where("provider IN ? AND user_id NOT IN (?)", off, s.db.Model(&credentialRow{}).Select("user_id"))
	if len(on) > 0 {
		q = q.Where("user_id NOT IN (?)", s.db.Model(&identityRow{}).Select("user_id").Where("provider IN ?", on))
	}
	e := q.Distinct("user_id").Count(&n).Error
	return n, e
}
