package application

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"slices"
	"sort"
)

func captureSkills(ctx context.Context, tx Transaction, r contracts.SkillRequest, fixed []contracts.SkillPin) (out contracts.SkillContext, err error) {
	out = contracts.SkillContext{OrganizationID: r.OrganizationID, ActorID: r.ActorID, Skills: []contracts.SkillPin{}, SourceGroups: []string{}, AssetIDs: []string{}}
	if len(r.IDs) > 10 {
		return out, ErrInvalid
	}
	seen := map[string]bool{}
	for i, id := range r.IDs {
		if id == "" || seen[id] {
			return out, ErrInvalid
		}
		seen[id] = true
		current, _, e := skillAccess(ctx, tx, r.OrganizationID, r.ActorID, id)
		if e != nil {
			return out, ErrForbidden
		}
		cv := current.Snapshot()
		if cv.Status != "active" {
			return out, ErrForbidden
		}
		if !cv.Builtin {
			d, e := tx.Store.Domain(ctx, r.OrganizationID, cv.DomainID)
			if e != nil || d.Snapshot().Archived {
				return out, ErrForbidden
			}
		}
		value := current
		if fixed != nil {
			if i >= len(fixed) || fixed[i].ID != id {
				return out, ErrForbidden
			}
			value, e = tx.Store.SkillVersion(ctx, r.OrganizationID, id, fixed[i].Revision)
			if e != nil {
				return out, ErrForbidden
			}
		}
		v := value.Snapshot()
		pin := contracts.SkillPin{ID: v.ID, Name: v.Name, Instruction: v.Instruction, Revision: v.Revision, Knowledge: []contracts.KnowledgePin{}}
		_, groups, assets, e := storedSources(ctx, tx, r.OrganizationID, r.ActorID, "skill", id)
		if e != nil {
			return out, ErrForbidden
		}
		out.SourceGroups = append(out.SourceGroups, groups...)
		out.AssetIDs = append(out.AssetIDs, assets...)
		instructionAssets := media.IDs(v.Instruction)
		gs, e := tx.References.SourceGroups(ctx, r.OrganizationID, r.ActorID, instructionAssets)
		if e != nil {
			return out, ErrForbidden
		}
		out.SourceGroups = append(out.SourceGroups, gs...)
		out.AssetIDs = append(out.AssetIDs, instructionAssets...)
		for _, k := range v.Knowledge {
			entry, _, doc, e := entryAccess(ctx, tx, r.OrganizationID, r.ActorID, k.ID)
			if e != nil {
				return out, ErrForbidden
			}
			ev := entry.Snapshot()
			if ev.Status != "active" {
				return out, ErrForbidden
			}
			kd, e := tx.Store.Domain(ctx, r.OrganizationID, ev.DomainID)
			if e != nil || kd.Snapshot().Archived {
				return out, ErrForbidden
			}
			version, e := tx.Store.Version(ctx, r.OrganizationID, k.ID, k.Version)
			if e != nil {
				return out, ErrForbidden
			}
			kv := version.Snapshot()
			if _, e = tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: ev.DocumentID, Revision: kv.DocumentRevision}); e != nil {
				return out, ErrForbidden
			}
			_, gs, as, e := storedSources(ctx, tx, r.OrganizationID, r.ActorID, "entry", k.ID)
			if e != nil {
				return out, ErrForbidden
			}
			out.SourceGroups = append(out.SourceGroups, gs...)
			out.SourceGroups = append(out.SourceGroups, doc.SourceGroups...)
			out.AssetIDs = append(out.AssetIDs, as...)
			pin.Knowledge = append(pin.Knowledge, contracts.KnowledgePin{ID: k.ID, Revision: k.Version, DocumentID: ev.DocumentID, DocumentRevision: kv.DocumentRevision, Body: domain.RenderContent(kv.Content)})
		}
		out.Skills = append(out.Skills, pin)
	}
	sort.Strings(out.SourceGroups)
	out.SourceGroups = slices.Compact(out.SourceGroups)
	sort.Strings(out.AssetIDs)
	out.AssetIDs = slices.Compact(out.AssetIDs)
	if len(out.SourceGroups) > 16 || len(out.AssetIDs) > 256 {
		return out, ErrInvalid
	}
	data, e := json.Marshal(out)
	if e != nil || len(data) > 192<<10 {
		return out, ErrInvalid
	}
	return out, nil
}
func (s *Service) VisibleSkills(ctx context.Context, r contracts.SkillRequest) (out []string, err error) {
	out = []string{}
	if len(r.IDs) > 10 {
		return nil, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, r.OrganizationID, r.ActorID, false); e != nil {
			return e
		}
		for _, id := range r.IDs {
			if _, _, e := skillAccess(ctx, tx, r.OrganizationID, r.ActorID, id); e != nil {
				if errors.Is(e, ErrNotFound) || errors.Is(e, ErrForbidden) {
					continue
				}
				return e
			}
			out = append(out, id)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) CaptureSkills(ctx context.Context, r contracts.SkillRequest) (out contracts.SkillContext, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, r.OrganizationID, r.ActorID, false); e != nil {
			return e
		}
		var e error
		out, e = captureSkills(ctx, tx, r, nil)
		return e
	})
	if err != nil {
		return contracts.SkillContext{}, err
	}
	return
}
func (s *Service) CheckSkills(ctx context.Context, in contracts.SkillContext) error {
	if len(in.Skills) > 10 {
		return ErrForbidden
	}
	ids := make([]string, 0, len(in.Skills))
	for _, v := range in.Skills {
		ids = append(ids, v.ID)
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, in.OrganizationID, in.ActorID, false); e != nil {
			return e
		}
		current, e := captureSkills(ctx, tx, contracts.SkillRequest{OrganizationID: in.OrganizationID, ActorID: in.ActorID, IDs: ids}, in.Skills)
		if e != nil {
			return e
		}
		expected, e := json.Marshal(in)
		if e != nil {
			return ErrForbidden
		}
		actual, e := json.Marshal(current)
		if e != nil || !bytes.Equal(expected, actual) {
			return ErrForbidden
		}
		return nil
	})
}
