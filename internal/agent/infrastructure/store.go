// Package infrastructure implements AI storage and provider adapters.
// Package infrastructure 实现 AI 存储与模型适配。
package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	"gorm.io/gorm"
)

type Store struct{ DB *gorm.DB }

func (s Store) Load(ctx context.Context) (app.Settings, string, error) {
	c := app.Settings{URL: "https://api.openai.com/v1", Minute: 5, Daily: 30, Total: 300, Output: 1024}
	var raw, key string
	var version int64
	e := s.DB.WithContext(ctx).Raw("SELECT settings,secret,version FROM agent_ai_settings WHERE id=1").Row().Scan(&raw, &key, &version)
	if e == nil {
		e = json.Unmarshal([]byte(raw), &c)
	}
	c.Version = version
	return c, key, e
}

func (s Store) Save(ctx context.Context, c app.Settings, k string) error {
	b, e := json.Marshal(c)
	if e != nil {
		return e
	}
	r := s.DB.WithContext(ctx).Exec("UPDATE agent_ai_settings SET settings=?,secret=?,version=version+1 WHERE id=1 AND version=?", string(b), k, c.Version)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return app.Conflict
	}
	return nil
}

func (s Store) Reserve(ctx context.Context, kind, visitor string, c app.Settings, now time.Time) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		day := now.Format(time.DateOnly)
		if kind == "chat" {
			if e := tx.Exec("DELETE FROM agent_ai_limits WHERE expires<=?", now.Unix()).Error; e != nil {
				return e
			}
			for _, v := range []struct {
				id     string
				limit  int
				period int64
			}{{"all", c.Total, 86400}, {"d" + visitor, c.Daily, 86400}, {"m" + visitor, c.Minute, 60}} {
				if err := tx.Exec("INSERT INTO agent_ai_limits(bucket,expires,calls) VALUES(?,?,0) ON CONFLICT(bucket) DO NOTHING", v.id, (now.Unix()/v.period+1)*v.period).Error; err != nil {
					return err
				}
				r := tx.Exec("UPDATE agent_ai_limits SET calls=calls+1 WHERE bucket=? AND calls < ?", v.id, v.limit)
				if r.Error != nil {
					return r.Error
				}
				if r.RowsAffected != 1 {
					return app.Limited
				}
			}
		}
		if err := tx.Exec("INSERT INTO agent_ai_usage(day,kind) VALUES(?,?) ON CONFLICT(day,kind) DO NOTHING", day, kind).Error; err != nil {
			return err
		}
		return tx.Exec("UPDATE agent_ai_usage SET calls=calls+1 WHERE day=? AND kind=?", day, kind).Error
	})
}

func (s Store) Finish(ctx context.Context, kind string, now time.Time, tokens int, failed bool) error {
	f := 0
	if failed {
		f = 1
	}
	return s.DB.WithContext(ctx).Exec("UPDATE agent_ai_usage SET failures=failures+?,tokens=tokens+? WHERE day=? AND kind=?", f, tokens, now.Format(time.DateOnly), kind).Error
}

func (s Store) Usage(ctx context.Context) ([]app.Usage, error) {
	rows := []app.Usage{}
	e := s.DB.WithContext(ctx).Table("agent_ai_usage").Order("day DESC,kind").Limit(90).Find(&rows).Error
	return rows, e
}
