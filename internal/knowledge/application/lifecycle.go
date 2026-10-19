package application

import (
	"context"
	"fmt"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"slices"
)

func maintainDomain(ctx context.Context, tx Transaction, org, actor, role, id string, active bool) error {
	if id == "" {
		if role == "owner" || role == "admin" {
			return nil
		}
		return ErrForbidden
	}
	d, e := tx.Store.Domain(ctx, org, id)
	if e != nil {
		return e
	}
	if !d.CanMaintain(actor, role) || (active && d.Snapshot().Archived) {
		return ErrForbidden
	}
	return nil
}
func (s *Service) SetEntryStatus(ctx context.Context, c StatusCommand) (out EntryView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		v, sources, _, e := entryAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
		if e != nil {
			return e
		}
		if e = maintainDomain(ctx, tx, c.OrganizationID, c.ActorID, role, v.Snapshot().DomainID, false); e != nil {
			return e
		}
		if e = v.SetStatus(c.ExpectedVersion, c.Status); e != nil {
			return e
		}
		if e = tx.Store.SaveEntry(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		version, e := tx.Store.Version(ctx, c.OrganizationID, c.ID, v.Snapshot().Revision)
		if e != nil {
			return e
		}
		out = entryView(v, sources, version)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.entry.status", c.ID})
	})
	if err != nil {
		return EntryView{}, err
	}
	return
}
func (s *Service) RestoreEntry(ctx context.Context, c RestoreCommand) (out EntryView, err error) {
	if c.Revision < 1 || c.ExpectedDocumentRevision < 1 || c.ExpectedDocumentVersion < 1 {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		v, sources, doc, e := entryAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
		if e != nil {
			return e
		}
		state := v.Snapshot()
		if state.Version != c.ExpectedVersion || doc.Revision != c.ExpectedDocumentRevision || doc.Version != c.ExpectedDocumentVersion {
			return ErrConflict
		}
		if e = maintainDomain(ctx, tx, c.OrganizationID, c.ActorID, role, state.DomainID, true); e != nil {
			return e
		}
		current, e := tx.Store.Version(ctx, c.OrganizationID, c.ID, state.Revision)
		if e != nil {
			return e
		}
		if (doc.Revision != state.DocumentRevision || doc.Body != domain.RenderContent(current.Snapshot().Content)) && !c.ConfirmIndependentEdit {
			return ErrConflict
		}
		old, e := tx.Store.Version(ctx, c.OrganizationID, c.ID, c.Revision)
		if e != nil {
			return e
		}
		body := domain.RenderContent(old.Snapshot().Content)
		groups, e := tx.Store.SourceGroups(ctx, c.OrganizationID, "entry", c.ID)
		if e != nil {
			return e
		}
		result, e := tx.Documents.MutateDocument(ctx, content.DocumentMutation{OrganizationID: c.OrganizationID, ActorID: c.ActorID, ID: state.DocumentID, Action: "edit", Body: &body, SourceGroups: groups, ExpectedRevision: doc.Revision, ExpectedVersion: doc.Version})
		if e != nil {
			return e
		}
		if e = v.Advance(c.ExpectedVersion, result.Document.Revision); e != nil {
			return e
		}
		if e = tx.Store.SaveEntry(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		version, e := domain.NewKnowledgeVersion(domain.VersionState{EntryID: c.ID, Version: v.Snapshot().Revision, DocumentRevision: result.Document.Revision, Content: old.Snapshot().Content})
		if e != nil {
			return e
		}
		if e = tx.Store.InsertVersion(ctx, c.OrganizationID, version); e != nil {
			return e
		}
		out = entryView(v, sources, version)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.entry.restored", c.ID})
	})
	if err != nil {
		return EntryView{}, err
	}
	return
}
func (s *Service) SaveSkill(ctx context.Context, c SkillCommand) (out SkillView, err error) {
	if len(c.Knowledge) > 20 {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		if e = maintainDomain(ctx, tx, c.OrganizationID, c.ActorID, role, c.DomainID, true); e != nil {
			return e
		}
		pins := []domain.KnowledgePinState{}
		sources := []Source{}
		groups := []string{}
		for _, p := range c.Knowledge {
			pins = append(pins, domain.KnowledgePinState{ID: p.ID, Version: p.Version})
			ss, gs, _, e := storedSources(ctx, tx, c.OrganizationID, c.ActorID, "entry", p.ID)
			if e != nil {
				return e
			}
			sources = append(sources, ss...)
			groups = append(groups, gs...)
		}
		if e = checkPins(ctx, tx, c.OrganizationID, c.ActorID, pins, true); e != nil {
			return e
		}
		assets := media.IDs(c.Instruction)
		assetGroups, e := tx.References.SourceGroups(ctx, c.OrganizationID, c.ActorID, assets)
		if e != nil {
			return ErrForbidden
		}
		groups = append(groups, assetGroups...)
		slices.Sort(groups)
		groups = slices.Compact(groups)
		if len(groups) > 16 {
			return ErrInvalid
		}
		var v domain.Skill
		if c.ID == "" {
			if c.ExpectedVersion != 0 {
				return ErrInvalid
			}
			id, e := cryptoutil.NewID()
			if e != nil {
				return e
			}
			v, e = domain.NewSkill(domain.SkillState{ID: id, OrganizationID: c.OrganizationID, DomainID: c.DomainID, Name: c.Name, Description: c.Description, Instruction: c.Instruction, Knowledge: pins})
			if e != nil {
				return e
			}
		} else {
			v, _, e = skillAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
			if e != nil {
				return e
			}
			if v.Snapshot().DomainID != c.DomainID {
				return ErrInvalid
			}
			oldGroups, e := tx.Store.SourceGroups(ctx, c.OrganizationID, "skill", c.ID)
			if e != nil {
				return e
			}
			for _, g := range groups {
				if !slices.Contains(oldGroups, g) {
					return ErrForbidden
				}
			}
			if e = v.Revise(c.ExpectedVersion, c.Name, c.Description, c.Instruction, pins); e != nil {
				return e
			}
		}
		if e = tx.Store.SaveSkill(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		if e = tx.Store.InsertSkillVersion(ctx, v); e != nil {
			return e
		}
		state := v.Snapshot()
		if e = tx.Store.AppendSources(ctx, c.OrganizationID, "skill", state.ID, fmt.Sprintf("revision:%d", state.Revision), sources, groups); e != nil {
			return e
		}
		if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Kind: "skill", ConsumerID: state.ID, Slot: fmt.Sprintf("revision:%d", state.Revision), AssetIDs: assets}); e != nil {
			return e
		}
		allSources, e := tx.Store.Sources(ctx, c.OrganizationID, "skill", state.ID)
		if e != nil {
			return e
		}
		out = skillView(v, allSources)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.skill.saved", state.ID})
	})
	if err != nil {
		return SkillView{}, err
	}
	return
}
func (s *Service) SetSkillStatus(ctx context.Context, c StatusCommand) (out SkillView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		v, sources, e := skillAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
		if e != nil {
			return e
		}
		if e = maintainDomain(ctx, tx, c.OrganizationID, c.ActorID, role, v.Snapshot().DomainID, false); e != nil {
			return e
		}
		if e = v.SetStatus(c.ExpectedVersion, c.Status); e != nil {
			return e
		}
		if e = tx.Store.SaveSkill(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		out = skillView(v, sources)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.skill.status", c.ID})
	})
	if err != nil {
		return SkillView{}, err
	}
	return
}
func (s *Service) RestoreSkill(ctx context.Context, c RestoreCommand) (out SkillView, err error) {
	if c.Revision < 1 {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		v, sources, e := skillAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
		if e != nil {
			return e
		}
		if e = maintainDomain(ctx, tx, c.OrganizationID, c.ActorID, role, v.Snapshot().DomainID, true); e != nil {
			return e
		}
		old, e := tx.Store.SkillVersion(ctx, c.OrganizationID, c.ID, c.Revision)
		if e != nil {
			return e
		}
		if e = checkPins(ctx, tx, c.OrganizationID, c.ActorID, old.Snapshot().Knowledge, true); e != nil {
			return e
		}
		if e = v.RestoreInstruction(c.ExpectedVersion, old.Snapshot()); e != nil {
			return e
		}
		if e = tx.Store.SaveSkill(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		if e = tx.Store.InsertSkillVersion(ctx, v); e != nil {
			return e
		}
		state := v.Snapshot()
		if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Kind: "skill", ConsumerID: c.ID, Slot: fmt.Sprintf("revision:%d", state.Revision), AssetIDs: media.IDs(state.Instruction)}); e != nil {
			return e
		}
		out = skillView(v, sources)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.skill.restored", c.ID})
	})
	if err != nil {
		return SkillView{}, err
	}
	return
}
