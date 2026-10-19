package application

import (
	"context"
	"fmt"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"slices"
)

// Approve binds the decision, Article, immutable versions, source references and audit to one short transaction.
// Approve 将审核、Article、不可变版本、来源引用及审计绑定到一个短事务。
func (s *Service) Approve(ctx context.Context, r ReviewCommand) (out CandidateView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, r.OrganizationID, r.ActorID, true)
		if e != nil {
			return e
		}
		c, _, e := candidateAccess(ctx, tx, Query{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: r.ID})
		if e != nil {
			return e
		}
		initial := c.Snapshot()
		if initial.KnowledgeApplied && !r.WithSkill {
			return ErrInvalid
		}
		if initial.Status != "pending" || initial.Version != r.ExpectedVersion {
			return ErrConflict
		}
		d, e := tx.Store.Domain(ctx, r.OrganizationID, initial.DomainID)
		if e != nil {
			return e
		}
		if d.Snapshot().Archived || !d.CanMaintain(r.ActorID, role) {
			return ErrForbidden
		}
		// Reviewing as an administrator never substitutes for the extraction's original human authority.
		// 管理员审核不能替换提炼时原始人类的当前授权。
		if _, e = tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: r.OrganizationID, UserID: initial.InitiatorID}); e != nil {
			return ErrForbidden
		}
		groups, assets, e := checkSources(ctx, tx, r.OrganizationID, initial.InitiatorID, sourceViews(initial.Sources))
		if e != nil {
			return ErrForbidden
		}
		// Another candidate may have been approved after extraction. Resolve again inside the catalog write barrier.
		// 提炼后可能已有另一候选通过审核，须在目录写屏障内再次关联，避免并发重复建档。
		if !initial.KnowledgeApplied && !initial.Edited && initial.Base.KnowledgeID == "" && (initial.Change == "new" || initial.Change == "supplement" || initial.Change == "duplicate") {
			matched, found, e := duplicateBase(ctx, tx, r.OrganizationID, r.ActorID, initial.DomainID, initial.Content)
			if e != nil {
				return e
			}
			if found {
				if e = c.BindDuplicate(initial.Version, matched); e != nil {
					return e
				}
				initial = c.Snapshot()
			}
		}
		if initial.Change == "duplicate" && initial.Base.KnowledgeID == "" && !initial.Edited {
			return ErrConflict
		}
		current, doc, e := bases(ctx, tx, r.OrganizationID, r.ActorID, initial.DomainID, initial.Base.KnowledgeID, initial.Base.SkillID)
		if e != nil {
			return e
		}
		if current != initial.Base {
			return ErrConflict
		}
		var entry domain.Entry
		duplicate := false
		if current.KnowledgeID != "" {
			entry, e = tx.Store.Entry(ctx, r.OrganizationID, current.KnowledgeID)
			if e != nil {
				return e
			}
			old, e := tx.Store.Version(ctx, r.OrganizationID, current.KnowledgeID, current.Knowledge)
			if e != nil {
				return e
			}
			if !initial.KnowledgeApplied && (entry.Snapshot().DocumentRevision != doc.Revision || doc.Body != domain.RenderContent(old.Snapshot().Content)) && !initial.Edited {
				return ErrConflict
			}
			if _, e = tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: r.OrganizationID, ActorID: initial.InitiatorID, ID: doc.ID, Action: "edit"}); e != nil {
				return ErrForbidden
			}
			// Every existing document reader must still read the complete new evidence, including private resources.
			// 现有文档每位读者都必须能读取全部新增证据，包括群消息中的私有文档及附件，而非仅比较群 ID。
			readers, e := tx.Documents.RestrictedReaders(ctx, content.DocumentRequest{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: doc.ID})
			if e != nil {
				return ErrForbidden
			}
			for _, reader := range readers {
				if _, _, e = checkSources(ctx, tx, r.OrganizationID, reader, sourceViews(initial.Sources)); e != nil {
					return ErrForbidden
				}
			}
			duplicate = initial.Change == "duplicate" && !initial.Edited && domain.SameConclusion(initial.Content, old.Snapshot().Content)
		}
		if !initial.KnowledgeApplied {
			if !duplicate {
				body := domain.RenderContent(initial.Content)
				mutation := content.DocumentMutation{ActorID: r.ActorID, OrganizationID: r.OrganizationID, SourceGroups: groups, Action: "create", Body: &body}
				if current.KnowledgeID == "" {
					id, e := cryptoutil.NewID()
					if e != nil {
						return e
					}
					title := d.Snapshot().Name
					slug := "knowledge-" + id
					category := "组织知识"
					mutation.Title = &title
					mutation.Slug = &slug
					mutation.Category = &category
					result, e := tx.Documents.MutateDocument(ctx, mutation)
					if e != nil {
						return e
					}
					doc = result.Document
					entry, e = domain.NewEntry(domain.EntryState{ID: id, OrganizationID: r.OrganizationID, DomainID: initial.DomainID, DocumentID: doc.ID, Title: doc.Title, DocumentRevision: doc.Revision})
					if e != nil {
						return e
					}
					if e = tx.Store.SaveEntry(ctx, entry, 0); e != nil {
						return e
					}
				} else {
					mutation.Action = "edit"
					mutation.ID = doc.ID
					mutation.ExpectedRevision = doc.Revision
					mutation.ExpectedVersion = doc.Version
					result, e := tx.Documents.MutateDocument(ctx, mutation)
					if e != nil {
						return e
					}
					doc = result.Document
					oldVersion := entry.Snapshot().Version
					if e = entry.Advance(oldVersion, doc.Revision); e != nil {
						return e
					}
					if e = tx.Store.SaveEntry(ctx, entry, oldVersion); e != nil {
						return e
					}
				}
				record, e := domain.NewKnowledgeVersion(domain.VersionState{EntryID: entry.Snapshot().ID, Version: entry.Snapshot().Revision, DocumentRevision: doc.Revision, Content: initial.Content})
				if e != nil {
					return e
				}
				if e = tx.Store.InsertVersion(ctx, r.OrganizationID, record); e != nil {
					return e
				}
			}
			es := entry.Snapshot()
			if e = c.ApplyKnowledge(initial.Version, current, es.ID, es.Revision, doc.Revision, duplicate); e != nil {
				return e
			}
			if e = tx.Store.AppendSources(ctx, r.OrganizationID, "entry", es.ID, fmt.Sprintf("revision:%d", es.Revision), sourceViews(initial.Sources), groups); e != nil {
				return e
			}
			if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: r.OrganizationID, ActorID: r.ActorID, Kind: "knowledge", ConsumerID: es.ID, Slot: "provenance:" + initial.ID, AssetIDs: assets}); e != nil {
				return e
			}
		}
		if r.WithSkill && c.Snapshot().Status == "pending" {
			state := c.Snapshot()
			entryID := state.Applied.KnowledgeID
			allGroups, e := tx.Store.SourceGroups(ctx, r.OrganizationID, "entry", entryID)
			if e != nil {
				return e
			}
			if e = tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: r.OrganizationID, ActorID: r.ActorID, GroupIDs: allGroups}); e != nil {
				return ErrForbidden
			}
			instruction := state.SkillInstruction
			if instruction == "" {
				instruction = fmt.Sprintf("适用：%s\n\n步骤：\n1. 读取获授权的固定版本知识。\n2. %s\n3. 核对证据、版本及当前权限。\n\n边界：不扩大目标或动作，不自动发布。", state.Content.Scope, state.Content.Conclusion)
			}
			for _, id := range media.IDs(instruction) {
				if !slices.Contains(assets, id) {
					return ErrInvalid
				}
			}
			var skill domain.Skill
			if state.Base.SkillID == "" {
				id, e := cryptoutil.NewID()
				if e != nil {
					return e
				}
				skill, e = domain.NewSkill(domain.SkillState{ID: id, OrganizationID: r.OrganizationID, DomainID: state.DomainID, Name: d.Snapshot().Name, Description: "依据领域知识的固定版本执行明确委托。", Instruction: instruction, Knowledge: []domain.KnowledgePinState{{ID: entryID, Version: state.Applied.Knowledge}}})
				if e != nil {
					return e
				}
				if e = tx.Store.SaveSkill(ctx, skill, 0); e != nil {
					return e
				}
			} else {
				skill, e = tx.Store.Skill(ctx, r.OrganizationID, state.Base.SkillID)
				if e != nil {
					return e
				}
				old := skill.Snapshot()
				if e = skill.Revise(old.Version, old.Name, old.Description, instruction, []domain.KnowledgePinState{{ID: entryID, Version: state.Applied.Knowledge}}); e != nil {
					return e
				}
				if e = tx.Store.SaveSkill(ctx, skill, old.Version); e != nil {
					return e
				}
			}
			if e = tx.Store.InsertSkillVersion(ctx, skill); e != nil {
				return e
			}
			sv := skill.Snapshot()
			if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: r.OrganizationID, ActorID: r.ActorID, Kind: "skill", ConsumerID: sv.ID, Slot: fmt.Sprintf("revision:%d", sv.Revision), AssetIDs: media.IDs(instruction)}); e != nil {
				return e
			}
			if e = tx.Store.AppendSources(ctx, r.OrganizationID, "skill", sv.ID, fmt.Sprintf("revision:%d", sv.Revision), sourceViews(state.Sources), allGroups); e != nil {
				return e
			}
			if e = c.AcceptSkill(state.Version, state.Base, sv.ID, sv.Revision); e != nil {
				return e
			}
		}
		if e = tx.Store.SaveCandidate(ctx, c, r.ExpectedVersion); e != nil {
			return e
		}
		out = candidateView(c)
		return tx.Audit.Record(ctx, AuditRecord{r.OrganizationID, r.ActorID, "knowledge.candidate.approved", r.ID})
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
