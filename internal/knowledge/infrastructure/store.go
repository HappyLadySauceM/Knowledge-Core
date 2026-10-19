package infrastructure

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
)

type Store struct{ db *gorm.DB }

func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type catalogRow struct {
	OrganizationID string `gorm:"primaryKey"`
}

func (catalogRow) TableName() string { return "knowledge_catalog" }

type domainRow struct {
	OrganizationID, ID, Name, Data string
	Version                        int64
}

func (domainRow) TableName() string { return "knowledge_domains" }

type aliasRow struct{ OrganizationID, Key, DomainID string }

func (aliasRow) TableName() string { return "knowledge_aliases" }

type entryRow struct {
	OrganizationID, ID, DomainID, DocumentID, Status, Data string
	Version, Revision                                      int64
}

func (entryRow) TableName() string { return "knowledge_entries" }

type versionRow struct {
	OrganizationID, EntryID, Data string
	Revision, DocumentRevision    int64
}

func (versionRow) TableName() string { return "knowledge_versions" }

type skillRow struct {
	OrganizationID, ID, DomainID, Status, Data string
	Version, Revision                          int64
}

func (skillRow) TableName() string { return "knowledge_skills" }

type skillVersionRow struct {
	OrganizationID, SkillID, Data string
	Revision                      int64
}

func (skillVersionRow) TableName() string { return "knowledge_skill_versions" }

type candidateRow struct {
	OrganizationID, ID, DomainID, InitiatorID, Status, Data string
	Version                                                 int64
}

func (candidateRow) TableName() string { return "knowledge_candidates" }

type sourceRow struct{ OrganizationID, Kind, ConsumerID, Slot, GroupID, SourceKey, Data string }

func (sourceRow) TableName() string { return "knowledge_sources" }

type provenanceRow struct{ OrganizationID, Kind, ConsumerID, GroupID string }

func (provenanceRow) TableName() string { return "knowledge_provenance" }
func encode(v any) (string, error) {
	b, e := json.Marshal(v)
	if e != nil || len(b) > 2<<20 {
		return "", domain.ErrInvalid
	}
	return string(b), nil
}
func decode(raw string, v any) error {
	if len(raw) == 0 || len(raw) > 2<<20 || json.Unmarshal([]byte(raw), v) != nil {
		return domain.ErrUnavailable
	}
	return nil
}
func found(e error) error {
	if errors.Is(e, gorm.ErrRecordNotFound) {
		return domain.ErrNotFound
	}
	return e
}
func saved(v *gorm.DB) error {
	if v.Error != nil {
		return v.Error
	}
	if v.RowsAffected != 1 {
		return domain.ErrConflict
	}
	return nil
}
func (s *Store) LockCatalog(ctx context.Context, org string, write bool) error {
	if e := s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&catalogRow{org}).Error; e != nil {
		return e
	}
	strength := "SHARE"
	if write {
		strength = "UPDATE"
	}
	var row catalogRow
	return s.db.WithContext(ctx).Clauses(clause.Locking{Strength: strength}).Where("organization_id = ?", org).Take(&row).Error
}
func (s *Store) Domain(ctx context.Context, org, id string) (domain.Domain, error) {
	var row domainRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Domain{}, found(e)
	}
	var state domain.DomainState
	if e := decode(row.Data, &state); e != nil {
		return domain.Domain{}, e
	}
	if state.ID != id || state.OrganizationID != org || state.Version != row.Version {
		return domain.Domain{}, domain.ErrUnavailable
	}
	return domain.RestoreDomain(state)
}
func (s *Store) SaveDomain(ctx context.Context, d domain.Domain, expected int64) error {
	v := d.Snapshot()
	data, e := encode(v)
	if e != nil {
		return e
	}
	row := domainRow{v.OrganizationID, v.ID, v.Name, data, v.Version}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		e = saved(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
	} else {
		e = saved(db.Model(&domainRow{}).Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Updates(map[string]any{"name": v.Name, "data": data, "version": v.Version}))
	}
	if e != nil {
		return e
	}
	if e = db.Where("organization_id = ? AND domain_id = ?", v.OrganizationID, v.ID).Delete(&aliasRow{}).Error; e != nil {
		return e
	}
	for _, key := range append([]string{v.Name}, v.Aliases...) {
		if e = saved(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&aliasRow{v.OrganizationID, strings.ToLower(strings.TrimSpace(key)), v.ID})); e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) Domains(ctx context.Context, q application.Query) ([]domain.Domain, error) {
	db := s.db.WithContext(ctx).Where("organization_id = ?", q.OrganizationID)
	if q.Search != "" {
		term := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search)) + "%"
		db = db.Where("(LOWER(name) LIKE ? ESCAPE '!' OR EXISTS (SELECT 1 FROM knowledge_aliases a WHERE a.organization_id = knowledge_domains.organization_id AND a.domain_id = knowledge_domains.id AND LOWER(a.key) LIKE ? ESCAPE '!'))", term, term)
	}
	var rows []domainRow
	if e := db.Order("id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.Domain{}
	for _, r := range rows {
		d, e := s.Domain(ctx, q.OrganizationID, r.ID)
		if e != nil {
			return nil, e
		}
		out = append(out, d)
	}
	return out, nil
}
func (s *Store) Entry(ctx context.Context, org, id string) (domain.Entry, error) {
	var row entryRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Entry{}, found(e)
	}
	var state domain.EntryState
	if e := decode(row.Data, &state); e != nil {
		return domain.Entry{}, e
	}
	if state.ID != id || state.OrganizationID != org || state.Version != row.Version || state.Revision != row.Revision {
		return domain.Entry{}, domain.ErrUnavailable
	}
	return domain.RestoreEntry(state)
}
func (s *Store) SaveEntry(ctx context.Context, d domain.Entry, expected int64) error {
	v := d.Snapshot()
	data, e := encode(v)
	if e != nil {
		return e
	}
	row := entryRow{v.OrganizationID, v.ID, v.DomainID, v.DocumentID, v.Status, data, v.Version, v.Revision}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		return saved(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
	}
	return saved(db.Model(&entryRow{}).Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Updates(map[string]any{"status": v.Status, "data": data, "version": v.Version, "revision": v.Revision}))
}
func (s *Store) Version(ctx context.Context, org, id string, revision int64) (domain.KnowledgeVersion, error) {
	var row versionRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND entry_id = ? AND revision = ?", org, id, revision).Take(&row).Error; e != nil {
		return domain.KnowledgeVersion{}, found(e)
	}
	var state domain.VersionState
	if e := decode(row.Data, &state); e != nil {
		return domain.KnowledgeVersion{}, e
	}
	if state.EntryID != id || state.Version != revision || state.DocumentRevision != row.DocumentRevision {
		return domain.KnowledgeVersion{}, domain.ErrUnavailable
	}
	return domain.NewKnowledgeVersion(state)
}
func (s *Store) InsertVersion(ctx context.Context, org string, v domain.KnowledgeVersion) error {
	state := v.Snapshot()
	data, e := encode(state)
	if e != nil {
		return e
	}
	return saved(s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&versionRow{org, state.EntryID, data, state.Version, state.DocumentRevision}))
}
func (s *Store) Skill(ctx context.Context, org, id string) (domain.Skill, error) {
	if builtin, ok := domain.BuiltinSkill(id); ok {
		return builtin, nil
	}
	var row skillRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Skill{}, found(e)
	}
	var state domain.SkillState
	if e := decode(row.Data, &state); e != nil {
		return domain.Skill{}, e
	}
	if state.ID != id || state.OrganizationID != org || state.Version != row.Version || state.Revision != row.Revision {
		return domain.Skill{}, domain.ErrUnavailable
	}
	return domain.RestoreSkill(state)
}
func (s *Store) SaveSkill(ctx context.Context, d domain.Skill, expected int64) error {
	if _, ok := domain.BuiltinSkill(d.Snapshot().ID); ok || d.Snapshot().Builtin {
		return domain.ErrForbidden
	}
	v := d.Snapshot()
	data, e := encode(v)
	if e != nil {
		return e
	}
	row := skillRow{v.OrganizationID, v.ID, v.DomainID, v.Status, data, v.Version, v.Revision}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		return saved(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
	}
	return saved(db.Model(&skillRow{}).Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Updates(map[string]any{"status": v.Status, "data": data, "version": v.Version, "revision": v.Revision}))
}
func (s *Store) InsertSkillVersion(ctx context.Context, v domain.Skill) error {
	state := v.Snapshot()
	data, e := encode(state)
	if e != nil {
		return e
	}
	return saved(s.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&skillVersionRow{state.OrganizationID, state.ID, data, state.Revision}))
}
func (s *Store) Candidate(ctx context.Context, org, id string) (domain.Candidate, error) {
	var row candidateRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND id = ?", org, id).Take(&row).Error; e != nil {
		return domain.Candidate{}, found(e)
	}
	var state domain.CandidateState
	if e := decode(row.Data, &state); e != nil {
		return domain.Candidate{}, e
	}
	if state.ID != id || state.OrganizationID != org || state.Version != row.Version {
		return domain.Candidate{}, domain.ErrUnavailable
	}
	return domain.RestoreCandidate(state)
}
func (s *Store) SaveCandidate(ctx context.Context, c domain.Candidate, expected int64) error {
	v := c.Snapshot()
	data, e := encode(v)
	if e != nil {
		return e
	}
	row := candidateRow{v.OrganizationID, v.ID, v.DomainID, v.InitiatorID, v.Status, data, v.Version}
	db := s.db.WithContext(ctx)
	if expected == 0 {
		return saved(db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row))
	}
	return saved(db.Model(&candidateRow{}).Where("organization_id = ? AND id = ? AND version = ?", v.OrganizationID, v.ID, expected).Updates(map[string]any{"domain_id": v.DomainID, "status": v.Status, "data": data, "version": v.Version}))
}
func (s *Store) Candidates(ctx context.Context, q application.Query) ([]domain.Candidate, error) {
	db := s.db.WithContext(ctx).Where("knowledge_candidates.organization_id = ?", q.OrganizationID)
	if len(q.ReadableGroups) == 0 {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_candidates.organization_id AND p.kind = 'candidate' AND p.consumer_id = knowledge_candidates.id)")
	} else {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_candidates.organization_id AND p.kind = 'candidate' AND p.consumer_id = knowledge_candidates.id AND p.group_id NOT IN ?)", q.ReadableGroups)
	}
	if q.DomainID != "" {
		db = db.Where("domain_id = ?", q.DomainID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	var rows []candidateRow
	if e := db.Order("id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.Candidate{}
	for _, r := range rows {
		c, e := s.Candidate(ctx, q.OrganizationID, r.ID)
		if e != nil {
			return nil, e
		}
		out = append(out, c)
	}
	return out, nil
}
func (s *Store) AppendSources(ctx context.Context, org, kind, id, slot string, sources []application.Source, groups []string) error {
	db := s.db.WithContext(ctx)
	for _, source := range sources {
		data, e := encode(source)
		if e != nil {
			return e
		}
		sum := sha256.Sum256([]byte(data))
		row := sourceRow{org, kind, id, slot, source.GroupID, hex.EncodeToString(sum[:]), data}
		var existing int64
		if e = db.Model(&sourceRow{}).Where("organization_id = ? AND kind = ? AND consumer_id = ? AND group_id = ? AND source_key = ?", org, kind, id, source.GroupID, row.SourceKey).Count(&existing).Error; e != nil {
			return e
		}
		if existing == 0 {
			if e = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; e != nil {
				return e
			}
		}
	}
	if _, e := s.Sources(ctx, org, kind, id); e != nil {
		return e
	}
	for _, group := range groups {
		if e := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&provenanceRow{org, kind, id, group}).Error; e != nil {
			return e
		}
	}
	return nil
}
func (s *Store) SourceGroups(ctx context.Context, org, kind, id string) ([]string, error) {
	var out []string
	e := s.db.WithContext(ctx).Model(&provenanceRow{}).Where("organization_id = ? AND kind = ? AND consumer_id = ?", org, kind, id).Order("group_id").Pluck("group_id", &out).Error
	return out, e
}
