package infrastructure

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"gorm.io/gorm"
	"strings"
)

func filterQuery(db *gorm.DB, q application.Query) *gorm.DB {
	db = db.Where("organization_id = ?", q.OrganizationID)
	if q.DomainID != "" {
		db = db.Where("domain_id = ?", q.DomainID)
	}
	if q.Status != "" {
		db = db.Where("status = ?", q.Status)
	}
	if q.Search != "" {
		term := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search)) + "%"
		db = db.Where("LOWER(data) LIKE ? ESCAPE '!'", term)
	}
	return db
}
func (s *Store) Entries(ctx context.Context, q application.Query) ([]domain.Entry, error) {
	var rows []entryRow
	summary := q
	summary.Search = ""
	db := filterQuery(s.db.WithContext(ctx).Model(&entryRow{}), summary)
	if q.Search != "" {
		term := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(q.Search)) + "%"
		db = db.Where("(LOWER(knowledge_entries.data) LIKE ? ESCAPE '!' OR EXISTS (SELECT 1 FROM knowledge_versions kv WHERE kv.organization_id = knowledge_entries.organization_id AND kv.entry_id = knowledge_entries.id AND kv.revision = knowledge_entries.revision AND LOWER(kv.data) LIKE ? ESCAPE '!'))", term, term)
	}
	if len(q.ReadableGroups) == 0 {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_entries.organization_id AND p.kind = 'entry' AND p.consumer_id = knowledge_entries.id)")
	} else {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_entries.organization_id AND p.kind = 'entry' AND p.consumer_id = knowledge_entries.id AND p.group_id NOT IN ?)", q.ReadableGroups)
	}
	if e := db.Order("id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.Entry{}
	for _, r := range rows {
		v, e := s.Entry(ctx, q.OrganizationID, r.ID)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Versions(ctx context.Context, q application.Query) ([]domain.KnowledgeVersion, error) {
	var rows []versionRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND entry_id = ?", q.OrganizationID, q.ID).Order("revision DESC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.KnowledgeVersion{}
	for _, r := range rows {
		v, e := s.Version(ctx, q.OrganizationID, q.ID, r.Revision)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Skills(ctx context.Context, q application.Query) ([]domain.Skill, error) {
	out := []domain.Skill{}
	builtins := []domain.Skill{}
	if q.DomainID == "" && (q.Status == "" || q.Status == "active") {
		for _, v := range domain.BuiltinSkills() {
			a := v.Snapshot()
			if q.Search == "" || strings.Contains(strings.ToLower(a.Name+"\n"+a.Description+"\n"+a.Instruction), strings.ToLower(q.Search)) {
				builtins = append(builtins, v)
			}
		}
	}
	// Page over the immutable registry prefix and organization rows as one sequence.
	// 将不可变注册表前缀与组织记录视为同一个分页序列，不重复或跳过组织记录。
	if q.Offset < len(builtins) {
		end := min(len(builtins), q.Offset+q.Limit)
		out = append(out, builtins[q.Offset:end]...)
		q.Limit -= len(out)
		q.Offset = 0
	} else {
		q.Offset -= len(builtins)
	}
	if q.Limit == 0 {
		return out, nil
	}
	var rows []skillRow
	db := filterQuery(s.db.WithContext(ctx).Model(&skillRow{}), q)
	if len(q.ReadableGroups) == 0 {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_skills.organization_id AND p.kind = 'skill' AND p.consumer_id = knowledge_skills.id)")
	} else {
		db = db.Where("NOT EXISTS (SELECT 1 FROM knowledge_provenance p WHERE p.organization_id = knowledge_skills.organization_id AND p.kind = 'skill' AND p.consumer_id = knowledge_skills.id AND p.group_id NOT IN ?)", q.ReadableGroups)
	}
	if e := db.Order("id").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	for _, r := range rows {
		v, e := s.Skill(ctx, q.OrganizationID, r.ID)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) SkillVersion(ctx context.Context, org, id string, revision int64) (domain.Skill, error) {
	if builtin, ok := domain.BuiltinSkill(id); ok {
		if revision != 1 {
			return domain.Skill{}, domain.ErrNotFound
		}
		return builtin, nil
	}
	var row skillVersionRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND skill_id = ? AND revision = ?", org, id, revision).Take(&row).Error; e != nil {
		return domain.Skill{}, found(e)
	}
	var state domain.SkillState
	if e := decode(row.Data, &state); e != nil {
		return domain.Skill{}, e
	}
	if state.OrganizationID != org || state.ID != id || state.Revision != revision {
		return domain.Skill{}, domain.ErrUnavailable
	}
	return domain.RestoreSkill(state)
}
func (s *Store) SkillVersions(ctx context.Context, q application.Query) ([]domain.Skill, error) {
	if builtin, ok := domain.BuiltinSkill(q.ID); ok {
		if q.Offset > 0 {
			return []domain.Skill{}, nil
		}
		return []domain.Skill{builtin}, nil
	}
	var rows []skillVersionRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND skill_id = ?", q.OrganizationID, q.ID).Order("revision DESC").Offset(q.Offset).Limit(q.Limit).Find(&rows).Error; e != nil {
		return nil, e
	}
	out := []domain.Skill{}
	for _, r := range rows {
		v, e := s.SkillVersion(ctx, q.OrganizationID, q.ID, r.Revision)
		if e != nil {
			return nil, e
		}
		out = append(out, v)
	}
	return out, nil
}
func (s *Store) Sources(ctx context.Context, org, kind, id string) ([]application.Source, error) {
	var rows []sourceRow
	if e := s.db.WithContext(ctx).Where("organization_id = ? AND kind = ? AND consumer_id = ?", org, kind, id).Order("slot, group_id, source_key").Limit(201).Find(&rows).Error; e != nil {
		return nil, e
	}
	if len(rows) > 200 {
		return nil, domain.ErrInvalid
	}
	out := []application.Source{}
	seen := map[string]bool{}
	for _, r := range rows {
		var v application.Source
		if e := decode(r.Data, &v); e != nil {
			return nil, e
		}
		if v.GroupID != r.GroupID {
			return nil, domain.ErrUnavailable
		}
		for _, m := range v.MessageIDs {
			seen[v.GroupID+":"+m] = true
		}
		if len(seen) > 200 {
			return nil, domain.ErrInvalid
		}
		out = append(out, v)
	}
	return out, nil
}
