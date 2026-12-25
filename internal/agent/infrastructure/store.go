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
		cutoff := now.Truncate(24*time.Hour).AddDate(0, 0, -364)
		if err := tx.Exec("DELETE FROM agent_ai_usage WHERE day < ?", cutoff.Format(time.DateOnly)).Error; err != nil {
			return err
		}
		if err := tx.Exec("DELETE FROM agent_ai_calls WHERE created < ?", cutoff.Unix()).Error; err != nil {
			return err
		}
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

func (s Store) Finish(ctx context.Context, call app.Call) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		f := 0
		if !call.Success {
			f = 1
		}
		day := time.Unix(call.Created, 0).UTC().Format(time.DateOnly)
		if err := tx.Exec("UPDATE agent_ai_usage SET failures=failures+?,tokens=tokens+? WHERE day=? AND kind=?", f, call.Tokens, day, call.Kind).Error; err != nil {
			return err
		}
		return tx.Exec("INSERT INTO agent_ai_calls(id,created,kind,model,tokens,success,duration_ms,input_tokens,output_tokens,failure) VALUES(?,?,?,?,?,?,?,?,?,?)", call.ID, call.Created, call.Kind, call.Model, call.Tokens, call.Success, call.DurationMS, call.InputTokens, call.OutputTokens, call.Failure).Error
	})
}

func (s Store) Calls(ctx context.Context, since int64, offset int) ([]app.Call, error) {
	rows := []app.Call{}
	err := s.DB.WithContext(ctx).Table("agent_ai_calls").Where("created >= ?", since).Order("created DESC,id").Offset(offset).Limit(21).Find(&rows).Error
	return rows, err
}

func (s Store) Usage(ctx context.Context) ([]app.Usage, error) {
	rows := []app.Usage{}
	since := time.Now().UTC().AddDate(0, 0, -364).Format(time.DateOnly)
	e := s.DB.WithContext(ctx).Table("agent_ai_usage").Where("day >= ?", since).Order("day DESC,kind").Find(&rows).Error
	return rows, e
}

// VisitCalls streams metadata in timeline order without loading change snapshots.
// VisitCalls 按时间线顺序流式读取元数据，不加载变更快照。
func (s Store) VisitCalls(ctx context.Context, start, end int64, visit func(app.Call)) error {
	q := s.DB.WithContext(ctx).Table("agent_ai_calls").Select("id,created,kind,model,tokens,success,duration_ms,input_tokens,output_tokens,failure").Where("created >= ? AND created < ?", start, end).Order("created DESC,id")
	rows, err := q.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v app.Call
		if err := rows.Scan(&v.ID, &v.Created, &v.Kind, &v.Model, &v.Tokens, &v.Success, &v.DurationMS, &v.InputTokens, &v.OutputTokens, &v.Failure); err != nil {
			return err
		}
		visit(v)
	}
	return rows.Err()
}
