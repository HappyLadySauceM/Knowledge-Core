package infrastructure

import (
	"context"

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

func (s MCPStore) Log(ctx context.Context, l app.MCPLog) error {
	return s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if e := tx.Table("identity_mcp_tokens").Where("id=?", l.TokenID).Update("last_used", l.Created).Error; e != nil {
			return e
		}
		if e := tx.Exec("DELETE FROM identity_mcp_logs WHERE created < ?", l.Created-30*86400).Error; e != nil {
			return e
		}
		return tx.Exec("INSERT INTO identity_mcp_logs(id,token_id,name,operation,target,success,created) VALUES(?,?,?,?,?,?,?)", l.ID, l.TokenID, l.Name, l.Operation, l.Target, l.Success, l.Created).Error
	})
}

func (s MCPStore) Logs(ctx context.Context) ([]app.MCPLog, error) {
	rows := []app.MCPLog{}
	e := s.DB.WithContext(ctx).Table("identity_mcp_logs").Order("created DESC,id").Limit(100).Find(&rows).Error
	return rows, e
}
