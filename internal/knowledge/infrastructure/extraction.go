package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type extractionConfigurationRow struct {
	OrganizationID, Data string
	Version              int64
}

func (extractionConfigurationRow) TableName() string { return "knowledge_extraction_configuration" }

type quietWindowRow struct {
	OrganizationID, GroupID, AuthorizerID, Data string
	Enabled                                     bool
	Version                                     int64
}

func (quietWindowRow) TableName() string { return "knowledge_quiet_windows" }

type extractionRow struct {
	ID, OrganizationID, GroupID, InitiatorID, Status, RunID, Data string
	AfterSequence, ThroughSequence, Version                       int64
	CreatedAt                                                     time.Time
}

func (extractionRow) TableName() string { return "knowledge_extractions" }

type extractionCursorRow struct {
	OrganizationID, GroupID string
	Sequence                int64
}

func (extractionCursorRow) TableName() string { return "knowledge_extraction_cursors" }
func (s *Store) ExtractionConfiguration(ctx context.Context, org string) (domain.ExtractionConfiguration, error) {
	var row extractionConfigurationRow
	e := s.db.WithContext(ctx).Where("organization_id = ?", org).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.RestoreExtractionConfiguration(domain.ExtractionConfigurationState{OrganizationID: org, Version: 1})
	}
	if e != nil {
		return domain.ExtractionConfiguration{}, e
	}
	var v domain.ExtractionConfigurationState
	if e = json.Unmarshal([]byte(row.Data), &v); e != nil {
		return domain.ExtractionConfiguration{}, e
	}
	if v.OrganizationID != row.OrganizationID || v.Version != row.Version {
		return domain.ExtractionConfiguration{}, domain.ErrInvalid
	}
	return domain.RestoreExtractionConfiguration(v)
}
func (s *Store) SaveExtractionConfiguration(ctx context.Context, v domain.ExtractionConfiguration, expected int64) error {
	state := v.Snapshot()
	data, e := json.Marshal(state)
	if e != nil {
		return e
	}
	if expected == 1 {
		r := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&extractionConfigurationRow{OrganizationID: state.OrganizationID, Data: string(data), Version: state.Version})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 1 {
			return nil
		}
	}
	r := s.db.WithContext(ctx).Model(&extractionConfigurationRow{}).Where("organization_id = ? AND version = ?", state.OrganizationID, expected).Updates(map[string]any{"data": string(data), "version": state.Version})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) QuietWindow(ctx context.Context, org, group string) (domain.QuietWindow, error) {
	var row quietWindowRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ?", org, group).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.RestoreQuietWindow(domain.QuietWindowState{OrganizationID: org, GroupID: group, Version: 1})
	}
	if e != nil {
		return domain.QuietWindow{}, e
	}
	var v domain.QuietWindowState
	if e = json.Unmarshal([]byte(row.Data), &v); e != nil {
		return domain.QuietWindow{}, e
	}
	if v.OrganizationID != row.OrganizationID || v.GroupID != row.GroupID || v.AuthorizerID != row.AuthorizerID || v.Enabled != row.Enabled || v.Version != row.Version {
		return domain.QuietWindow{}, domain.ErrInvalid
	}
	return domain.RestoreQuietWindow(v)
}

// DueQuietWindows returns enabled windows; due evaluation happens through the collaboration window contract.
// DueQuietWindows 仅返回开启的窗口；到期评估通过协作窗口契约完成。
func (s *Store) DueQuietWindows(ctx context.Context, now time.Time, offset, limit int) ([]application.QuietWindowCandidate, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	var rows []quietWindowRow
	if e := s.db.WithContext(ctx).Where("enabled = ?", true).Order("organization_id, group_id").Offset(offset).Limit(limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]application.QuietWindowCandidate, 0, len(rows))
	for _, row := range rows {
		out = append(out, application.QuietWindowCandidate{OrganizationID: row.OrganizationID, GroupID: row.GroupID, AuthorizerID: row.AuthorizerID})
	}
	return out, nil
}
func (s *Store) SaveQuietWindow(ctx context.Context, v domain.QuietWindow, expected int64) error {
	state := v.Snapshot()
	data, e := json.Marshal(state)
	if e != nil {
		return e
	}
	if expected == 1 {
		r := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&quietWindowRow{OrganizationID: state.OrganizationID, GroupID: state.GroupID, AuthorizerID: state.AuthorizerID, Enabled: state.Enabled, Data: string(data), Version: state.Version})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 1 {
			return nil
		}
	}
	r := s.db.WithContext(ctx).Model(&quietWindowRow{}).Where("organization_id = ? AND group_id = ? AND version = ?", state.OrganizationID, state.GroupID, expected).Updates(map[string]any{"data": string(data), "version": state.Version, "enabled": state.Enabled, "authorizer_id": state.AuthorizerID})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func decodeExtraction(row extractionRow) (domain.Extraction, error) {
	var v domain.ExtractionState
	if len(row.Data) > 128<<10 {
		return domain.Extraction{}, domain.ErrInvalid
	}
	if e := json.Unmarshal([]byte(row.Data), &v); e != nil {
		return domain.Extraction{}, e
	}
	if v.ID != row.ID || v.OrganizationID != row.OrganizationID || v.GroupID != row.GroupID || v.InitiatorID != row.InitiatorID || v.Status != row.Status || v.RunID != row.RunID || v.Version != row.Version || v.After != row.AfterSequence || v.Through != row.ThroughSequence || !v.CreatedAt.Equal(row.CreatedAt) {
		return domain.Extraction{}, domain.ErrInvalid
	}
	return domain.RestoreExtraction(v)
}
func (s *Store) Extraction(ctx context.Context, org, id string) (domain.Extraction, error) {
	var row extractionRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.Extraction{}, domain.ErrNotFound
	}
	if e != nil {
		return domain.Extraction{}, e
	}
	return decodeExtraction(row)
}
func (s *Store) SaveExtraction(ctx context.Context, v domain.Extraction, expected int64) error {
	state := v.Snapshot()
	data, e := json.Marshal(state)
	if e != nil {
		return e
	}
	if expected == 0 {
		return s.db.WithContext(ctx).Create(&extractionRow{ID: state.ID, OrganizationID: state.OrganizationID, GroupID: state.GroupID, InitiatorID: state.InitiatorID, Status: state.Status, RunID: state.RunID, Data: string(data), AfterSequence: state.After, ThroughSequence: state.Through, Version: state.Version, CreatedAt: state.CreatedAt}).Error
	}
	r := s.db.WithContext(ctx).Model(&extractionRow{}).Where("organization_id = ? AND id = ? AND version = ?", state.OrganizationID, state.ID, expected).Updates(map[string]any{"data": string(data), "version": state.Version, "status": state.Status, "run_id": state.RunID})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) Extractions(ctx context.Context, q application.Query) ([]domain.Extraction, error) {
	var rows []extractionRow
	db := s.db.WithContext(ctx).Where("organization_id = ?", q.OrganizationID)
	if q.ID != "" {
		db = db.Where("group_id = ?", q.ID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if len(q.ReadableGroups) == 0 {
		return []domain.Extraction{}, nil
	}
	if e := db.Where("group_id IN ?", q.ReadableGroups).Order("created_at DESC, id ASC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := make([]domain.Extraction, 0, len(rows))
	for _, row := range rows {
		v, e := decodeExtraction(row)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) ExtractionCursor(ctx context.Context, org, group string) (int64, error) {
	var row extractionCursorRow
	e := s.db.WithContext(ctx).Where("organization_id = ? AND group_id = ?", org, group).Take(&row).Error
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return row.Sequence, e
}
func (s *Store) AdvanceExtractionCursor(ctx context.Context, org, group string, sequence int64) error {
	if sequence < 1 {
		return domain.ErrInvalid
	}
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "organization_id"}, {Name: "group_id"}}, DoUpdates: clause.Assignments(map[string]any{"sequence": gorm.Expr("CASE WHEN knowledge_extraction_cursors.sequence < ? THEN ? ELSE knowledge_extraction_cursors.sequence END", sequence, sequence)})}).Create(&extractionCursorRow{OrganizationID: org, GroupID: group, Sequence: sequence}).Error
}
