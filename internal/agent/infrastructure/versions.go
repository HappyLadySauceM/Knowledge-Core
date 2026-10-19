package infrastructure

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"gorm.io/gorm"
)

func (s *Store) ConnectionVersion(ctx context.Context, org, id string, version int64) (domain.Connection, error) {
	var row connectionRow
	e := s.db.WithContext(ctx).Table("agent_connection_versions").Where("organization_id = ? AND id = ? AND version = ?", org, id, version).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Connection{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Connection{}, e
	}
	return decodeConnection(row)
}
func (s *Store) AgentVersion(ctx context.Context, org, id string, version int64) (domain.Agent, error) {
	var row agentRow
	e := s.db.WithContext(ctx).Table("agent_configuration_versions").Where("organization_id = ? AND id = ? AND version = ?", org, id, version).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Agent{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Agent{}, e
	}
	return decodeAgent(row)
}
func (s *Store) DisabledSince(ctx context.Context, org, id string, version int64) (bool, error) {
	var count int64
	e := s.db.WithContext(ctx).Table("agent_configuration_versions").Where("organization_id = ? AND id = ? AND version > ? AND enabled = ?", org, id, version, false).Count(&count).Error
	return count > 0, e
}
