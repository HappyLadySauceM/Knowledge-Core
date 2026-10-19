package application

import (
	"context"
	"errors"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"slices"
	"sort"
)

func page(q *Query) error {
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 || len(q.Search) > 200 || (q.Status != "" && q.Status != "active" && q.Status != "disabled") {
		return ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	return nil
}
func storedSources(ctx context.Context, tx Transaction, org, actor, kind, id string) (sources []Source, groups, assets []string, err error) {
	groups, err = tx.Store.SourceGroups(ctx, org, kind, id)
	if err != nil {
		return
	}
	if err = tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: org, ActorID: actor, GroupIDs: groups}); err != nil {
		err = ErrNotFound
		return
	}
	sources, err = tx.Store.Sources(ctx, org, kind, id)
	if err != nil {
		return
	}
	for _, source := range sources {
		var gs, as []string
		gs, as, err = checkSources(ctx, tx, org, actor, []Source{source})
		if err != nil {
			err = ErrNotFound
			return
		}
		groups = append(groups, gs...)
		assets = append(assets, as...)
	}
	sort.Strings(groups)
	groups = slices.Compact(groups)
	sort.Strings(assets)
	assets = slices.Compact(assets)
	if len(groups) > 16 || len(assets) > 256 {
		err = ErrInvalid
	}
	return
}
func entryAccess(ctx context.Context, tx Transaction, org, actor, id string) (entry domain.Entry, sources []Source, doc content.Document, err error) {
	entry, err = tx.Store.Entry(ctx, org, id)
	if err != nil {
		return
	}
	sources, _, _, err = storedSources(ctx, tx, org, actor, "entry", id)
	if err != nil {
		return
	}
	v := entry.Snapshot()
	doc, err = tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: org, ActorID: actor, ID: v.DocumentID})
	if err != nil {
		err = ErrNotFound
	}
	return
}
func entryView(v domain.Entry, sources []Source, version domain.KnowledgeVersion) EntryView {
	a := v.Snapshot()
	b := version.Snapshot()
	return EntryView{ID: a.ID, OrganizationID: a.OrganizationID, DomainID: a.DomainID, DocumentID: a.DocumentID, Title: a.Title, Status: a.Status, Version: a.Version, Revision: a.Revision, DocumentRevision: a.DocumentRevision, Content: contentView(b.Content), Sources: sources}
}
func (s *Service) Entry(ctx context.Context, q Query) (out EntryView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		v, sources, _, e := entryAccess(ctx, tx, q.OrganizationID, q.ActorID, q.ID)
		if e != nil {
			return e
		}
		version, e := tx.Store.Version(ctx, q.OrganizationID, q.ID, v.Snapshot().Revision)
		if e != nil {
			return e
		}
		out = entryView(v, sources, version)
		out.Helpful, e = tx.Store.Helpful(ctx, q.OrganizationID, q.ID)
		return e
	})
	if err != nil {
		return EntryView{}, err
	}
	return
}
func (s *Service) Entries(ctx context.Context, q Query) (out []EntryView, err error) {
	out = []EntryView{}
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		var e error
		q.ReadableGroups, e = tx.Sources.ReadableGroups(ctx, q.OrganizationID, q.ActorID)
		if e != nil {
			return e
		}
		values, e := tx.Store.Entries(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			_, sources, _, e := entryAccess(ctx, tx, q.OrganizationID, q.ActorID, v.Snapshot().ID)
			if errors.Is(e, ErrNotFound) {
				continue
			}
			if e != nil {
				return e
			}
			version, e := tx.Store.Version(ctx, q.OrganizationID, v.Snapshot().ID, v.Snapshot().Revision)
			if e != nil {
				return e
			}
			value := entryView(v, sources, version)
			value.Helpful, e = tx.Store.Helpful(ctx, q.OrganizationID, v.Snapshot().ID)
			if e != nil {
				return e
			}
			out = append(out, value)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) Versions(ctx context.Context, q Query) (out []VersionView, err error) {
	out = []VersionView{}
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		if _, _, _, e := entryAccess(ctx, tx, q.OrganizationID, q.ActorID, q.ID); e != nil {
			return e
		}
		values, e := tx.Store.Versions(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			a := v.Snapshot()
			out = append(out, VersionView{a.Version, a.DocumentRevision, contentView(a.Content)})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func skillAccess(ctx context.Context, tx Transaction, org, actor, id string) (skill domain.Skill, sources []Source, err error) {
	skill, err = tx.Store.Skill(ctx, org, id)
	if err != nil {
		return
	}
	sources, _, _, err = storedSources(ctx, tx, org, actor, "skill", id)
	if err != nil {
		return
	}
	if _, err = tx.References.SourceGroups(ctx, org, actor, media.IDs(skill.Snapshot().Instruction)); err != nil {
		err = ErrNotFound
		return
	}
	err = checkPins(ctx, tx, org, actor, skill.Snapshot().Knowledge, false)
	return
}
func checkPins(ctx context.Context, tx Transaction, org, actor string, pins []domain.KnowledgePinState, active bool) error {
	for _, p := range pins {
		entry, _, _, e := entryAccess(ctx, tx, org, actor, p.ID)
		if e != nil {
			return e
		}
		if active && entry.Snapshot().Status != "active" {
			return ErrForbidden
		}
		d, e := tx.Store.Domain(ctx, org, entry.Snapshot().DomainID)
		if e != nil {
			return e
		}
		if active && d.Snapshot().Archived {
			return ErrForbidden
		}
		v, e := tx.Store.Version(ctx, org, p.ID, p.Version)
		if e != nil {
			return e
		}
		if _, e = tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: org, ActorID: actor, ID: entry.Snapshot().DocumentID, Revision: v.Snapshot().DocumentRevision}); e != nil {
			return ErrNotFound
		}
	}
	return nil
}
func skillView(v domain.Skill, sources []Source) SkillView {
	a := v.Snapshot()
	pins := []Pin{}
	for _, p := range a.Knowledge {
		pins = append(pins, Pin{p.ID, p.Version})
	}
	return SkillView{ID: a.ID, OrganizationID: a.OrganizationID, DomainID: a.DomainID, Name: a.Name, Description: a.Description, Instruction: a.Instruction, Status: a.Status, Version: a.Version, Revision: a.Revision, Builtin: a.Builtin, Knowledge: pins, Sources: sources}
}
func (s *Service) Skill(ctx context.Context, q Query) (out SkillView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		v, sources, e := skillAccess(ctx, tx, q.OrganizationID, q.ActorID, q.ID)
		if e != nil {
			return e
		}
		out = skillView(v, sources)
		return nil
	})
	if err != nil {
		return SkillView{}, err
	}
	return
}
func (s *Service) Skills(ctx context.Context, q Query) (out []SkillView, err error) {
	out = []SkillView{}
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		var e error
		q.ReadableGroups, e = tx.Sources.ReadableGroups(ctx, q.OrganizationID, q.ActorID)
		if e != nil {
			return e
		}
		values, e := tx.Store.Skills(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			_, sources, e := skillAccess(ctx, tx, q.OrganizationID, q.ActorID, v.Snapshot().ID)
			if errors.Is(e, ErrNotFound) {
				continue
			}
			if e != nil {
				return e
			}
			out = append(out, skillView(v, sources))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) SkillVersions(ctx context.Context, q Query) (out []SkillView, err error) {
	out = []SkillView{}
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		_, sources, e := skillAccess(ctx, tx, q.OrganizationID, q.ActorID, q.ID)
		if e != nil {
			return e
		}
		values, e := tx.Store.SkillVersions(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			if _, e = tx.References.SourceGroups(ctx, q.OrganizationID, q.ActorID, media.IDs(v.Snapshot().Instruction)); e != nil {
				return ErrNotFound
			}
			if e = checkPins(ctx, tx, q.OrganizationID, q.ActorID, v.Snapshot().Knowledge, false); e != nil {
				return e
			}
			out = append(out, skillView(v, sources))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
