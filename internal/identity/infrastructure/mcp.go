package infrastructure

import (
	"context"
	"encoding/json"
	"time"

	app "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"gorm.io/gorm"
)

type MCPStore struct{ DB *gorm.DB }

func (s MCPStore) Enabled(ctx context.Context) (bool, error) {
	var v bool
	e := s.DB.WithContext(ctx).Table("identity_mcp_state").Select("enabled").Row().Scan(&v)
	return v, e
}

func (s MCPStore) Switch(ctx context.Context, v bool) error {
	return s.DB.WithContext(ctx).Table("identity_mcp_state").Where("id=1").Update("enabled", v).Error
}

func (s MCPStore) Tokens(ctx context.Context, a string) ([]app.MCPToken, error) {
	rows := []app.MCPToken{}
	e := s.DB.WithContext(ctx).Table("identity_mcp_tokens").Where("actor=?", a).Order("name,id").Find(&rows).Error
	return rows, e
}

func (s MCPStore) Find(ctx context.Context, d string) (app.MCPToken, error) {
	var t app.MCPToken
	e := s.DB.WithContext(ctx).Table("identity_mcp_tokens").Where("digest=? AND EXISTS (SELECT 1 FROM identity_mcp_state WHERE enabled)", d).Take(&t).Error
	return t, e
}

func (s MCPStore) Save(ctx context.Context, t app.MCPToken, mode string) error {
	q := s.DB.WithContext(ctx).Table("identity_mcp_tokens")
	if mode == "create" {
		return s.DB.WithContext(ctx).Exec("INSERT INTO identity_mcp_tokens(id,actor,security_version,name,digest,scopes,expires) VALUES(?,?,?,?,?,?,?)", t.ID, t.Actor, t.SecurityVersion, t.Name, t.Digest, t.Scopes, t.Expires).Error
	}
	q = q.Where("id=? AND actor=?", t.ID, t.Actor)
	if mode == "update" {
		q = q.Select("name", "scopes", "expires")
	}
	r := q.Updates(t)
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return app.ErrMCP
	}
	return nil
}

func (s MCPStore) Revoke(ctx context.Context, a, id string) error {
	return s.DB.WithContext(ctx).Exec("DELETE FROM identity_mcp_tokens WHERE actor=? AND id=?", a, id).Error
}

func (s MCPStore) Log(ctx context.Context, l app.MCPLog, changes []app.MCPChange) error {
	if changes == nil {
		changes = []app.MCPChange{}
	}
	raw, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Table("identity_mcp_tokens").Where("id=?", l.TokenID).Update("last_used", l.Created).Error; e != nil {
			return e
		}
		if e := tx.Exec("DELETE FROM identity_mcp_logs WHERE created < ?", time.Unix(l.Created, 0).UTC().Truncate(24*time.Hour).AddDate(0, 0, -364).Unix()).Error; e != nil {
			return e
		}
		return tx.Exec("INSERT INTO identity_mcp_logs(id,token_id,name,operation,target,success,created,target_name,failure,changes,duration_ms,impact,added,removed) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)", l.ID, l.TokenID, l.Name, l.Operation, l.Target, l.Success, l.Created, l.TargetName, l.Failure, string(raw), l.DurationMS, l.Impact, l.Added, l.Removed).Error
	})
}

func (s MCPStore) history(ctx context.Context, since int64, token string) *gorm.DB {
	q := s.DB.WithContext(ctx).Table("identity_mcp_logs").Where("created >= ?", since)
	if token != "" {
		q = q.Where("token_id = ?", token)
	}
	return q
}

func (s MCPStore) Logs(ctx context.Context, since int64, token string, offset, limit int) ([]app.MCPLog, error) {
	rows := []app.MCPLog{}
	e := s.history(ctx, since, token).Select("id,token_id,name,operation,target,success,created,target_name,failure,duration_ms,impact,added,removed").Order("created DESC,id").Offset(offset).Limit(min(limit, 100)).Find(&rows).Error
	return rows, e
}

func (s MCPStore) Usage(ctx context.Context, token string) ([]app.MCPUsage, error) {
	since := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -364).Unix()
	var buckets []struct{ EpochDay, Calls, Failures int64 }
	err := s.history(ctx, since, token).Select("created / 86400 AS epoch_day, COUNT(*) AS calls, SUM(CASE WHEN success THEN 0 ELSE 1 END) AS failures").Group("epoch_day").Order("epoch_day DESC").Scan(&buckets).Error
	rows := make([]app.MCPUsage, len(buckets))
	for i, b := range buckets {
		rows[i] = app.MCPUsage{Day: time.Unix(b.EpochDay*86400, 0).UTC().Format(time.DateOnly), Calls: b.Calls, Failures: b.Failures}
	}
	return rows, err
}

func (s MCPStore) Changes(ctx context.Context, id string) ([]app.MCPChange, error) {
	var raw string
	since := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -364).Unix()
	if err := s.history(ctx, since, "").Select("changes").Where("id=?", id).Row().Scan(&raw); err != nil {
		return nil, err
	}
	if raw == "" {
		return nil, nil
	}
	var changes []app.MCPChange
	err := json.Unmarshal([]byte(raw), &changes)
	return changes, err
}

// VisitLogs streams metadata in timeline order without loading change snapshots.
// VisitLogs 按时间线顺序流式读取元数据，不加载变更快照。
func (s MCPStore) VisitLogs(ctx context.Context, start, end int64, visit func(app.MCPLog)) error {
	q := s.DB.WithContext(ctx).Table("identity_mcp_logs").Select("id,token_id,name,operation,target,success,created,target_name,failure,duration_ms,impact,added,removed").Where("created >= ? AND created < ?", start, end).Order("created DESC,id")
	rows, err := q.Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var v app.MCPLog
		if err := rows.Scan(&v.ID, &v.TokenID, &v.Name, &v.Operation, &v.Target, &v.Success, &v.Created, &v.TargetName, &v.Failure, &v.DurationMS, &v.Impact, &v.Added, &v.Removed); err != nil {
			return err
		}
		visit(v)
	}
	return rows.Err()
}
