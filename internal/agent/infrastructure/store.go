package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db} }

type connectionRow struct {
	ID, OrganizationID, Name, Protocol, BaseURL, EncryptedKey, Models string
	Version                                                           int64
	UpdatedAt                                                         time.Time
}
type agentRow struct {
	ID, OrganizationID, Name, Duty, Prompt, ConnectionID, Model string
	Enabled                                                     bool
	Version                                                     int64
	UpdatedAt                                                   time.Time
	SkillIDs                                                    string
}

func (connectionRow) TableName() string { return "agent_connections" }
func (agentRow) TableName() string      { return "agent_configurations" }
func locked(db *gorm.DB) *gorm.DB       { return db.Clauses(clause.Locking{Strength: "UPDATE"}) }
func decodeConnection(r connectionRow) (domain.Connection, error) {
	var models []string
	if json.Unmarshal([]byte(r.Models), &models) != nil {
		return domain.Connection{}, domain.ErrUnavailable
	}
	return domain.NewConnection(domain.ConnectionState{ID: r.ID, OrganizationID: r.OrganizationID, Name: r.Name, Protocol: r.Protocol, BaseURL: r.BaseURL, EncryptedKey: r.EncryptedKey, Models: models, Version: r.Version})
}
func decodeAgent(r agentRow) (domain.Agent, error) {
	var ids []string
	if json.Unmarshal([]byte(r.SkillIDs), &ids) != nil {
		return domain.Agent{}, domain.ErrUnavailable
	}
	return domain.NewAgent(domain.AgentState{ID: r.ID, OrganizationID: r.OrganizationID, Name: r.Name, Duty: r.Duty, Prompt: r.Prompt, ConnectionID: r.ConnectionID, Model: r.Model, Enabled: r.Enabled, Version: r.Version, SkillIDs: ids})
}
func (s *Store) Connection(ctx context.Context, org, id string) (domain.Connection, error) {
	var r connectionRow
	e := locked(s.db.WithContext(ctx)).Table("agent_connections").Where("organization_id = ? AND id = ?", org, id).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Connection{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Connection{}, e
	}
	return decodeConnection(r)
}
func (s *Store) Connections(ctx context.Context, org string, offset, limit int) ([]domain.Connection, error) {
	var rows []connectionRow
	if e := s.db.WithContext(ctx).Table("agent_connections").Where("organization_id = ?", org).Order("id").Offset(offset).Limit(limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]domain.Connection, 0, len(rows))
	for _, r := range rows {
		v, e := decodeConnection(r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) SaveConnection(ctx context.Context, c domain.Connection, expected int64) error {
	v := c.Snapshot()
	data, e := json.Marshal(v.Models)
	if e != nil {
		return e
	}
	r := connectionRow{v.ID, v.OrganizationID, v.Name, v.Protocol, v.BaseURL, v.EncryptedKey, string(data), v.Version, time.Now().UTC()}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		e = db.Table("agent_connections").Create(&r).Error
	} else {
		result := db.Table("agent_connections").Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Select("name", "protocol", "base_url", "encrypted_key", "models", "version", "updated_at").Updates(&r)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return domain.ErrConflict
		}
	}
	if e != nil {
		return e
	}
	return db.Table("agent_connection_versions").Create(&r).Error
}
func (s *Store) RemoveConnection(ctx context.Context, org, id string, expected int64) error {
	result := s.db.WithContext(ctx).Table("agent_connections").Where("organization_id = ? AND id = ? AND version = ?", org, id, expected).Delete(&connectionRow{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) ConnectionModelsInUse(ctx context.Context, org, id string) ([]string, error) {
	var models []string
	e := s.db.WithContext(ctx).Table("agent_configurations").Where("organization_id = ? AND connection_id = ?", org, id).Distinct("model").Pluck("model", &models).Error
	return models, e
}
func (s *Store) InspectAgent(ctx context.Context, org, id string) (domain.Agent, error) {
	var r agentRow
	e := s.db.WithContext(ctx).Table("agent_configurations").Where("organization_id = ? AND id = ?", org, id).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Agent{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Agent{}, e
	}
	return decodeAgent(r)
}
func (s *Store) Agent(ctx context.Context, org, id string) (domain.Agent, error) {
	var r agentRow
	e := locked(s.db.WithContext(ctx)).Table("agent_configurations").Where("organization_id = ? AND id = ?", org, id).Take(&r).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Agent{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Agent{}, e
	}
	return decodeAgent(r)
}
func (s *Store) Agents(ctx context.Context, org string, offset, limit int) ([]domain.Agent, error) {
	var rows []agentRow
	if e := s.db.WithContext(ctx).Table("agent_configurations").Where("organization_id = ?", org).Order("id").Offset(offset).Limit(limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]domain.Agent, 0, len(rows))
	for _, r := range rows {
		v, e := decodeAgent(r)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) SaveAgent(ctx context.Context, a domain.Agent, expected int64) error {
	v := a.Snapshot()
	ids, e := json.Marshal(v.SkillIDs)
	if e != nil {
		return e
	}
	r := agentRow{v.ID, v.OrganizationID, v.Name, v.Duty, v.Prompt, v.ConnectionID, v.Model, v.Enabled, v.Version, time.Now().UTC(), string(ids)}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		if e := db.Table("agent_configurations").Create(&r).Error; e != nil {
			return e
		}
	} else {
		result := db.Table("agent_configurations").Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Select("name", "duty", "prompt", "connection_id", "model", "enabled", "version", "updated_at", "skill_ids").Updates(&r)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return domain.ErrConflict
		}
	}
	return db.Table("agent_configuration_versions").Create(&r).Error
}
