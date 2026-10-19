package assembly_test

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"sync"
	"testing"
	"time"
)

type knowledgeFailWork struct{ base knowledge.UnitOfWork }

func (w knowledgeFailWork) Within(ctx context.Context, fn func(knowledge.Transaction) error) error {
	return w.base.Within(ctx, func(tx knowledge.Transaction) error { tx.Audit = knowledgeFailAudit{}; return fn(tx) })
}

type knowledgeFailAudit struct{}

func (knowledgeFailAudit) Record(context.Context, knowledge.AuditRecord) error {
	return errors.New("knowledge audit unavailable")
}
func TestKnowledgeReviewAtomicVersionsPartialDecisionAndOriginalAuthority(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			reviewer := string(f.account(t, "knowledge-reviewer@example.com").Snapshot().ID)
			m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), reviewer, orgdomain.RoleMember)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
				t.Fatal(e)
			}
			outsider := string(f.account(t, "knowledge-outsider@example.com").Snapshot().ID)
			admin, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), outsider, orgdomain.RoleAdmin)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, admin); e != nil {
				t.Fatal(e)
			}
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil))
			g, e := chats.SaveGroup(f.ctx, chat.GroupCommand{OrganizationID: org, ActorID: owner, Name: "Knowledge private discussion", Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: reviewer, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			files, e := media.New(assembly.NewMediaWork(f.db, nil), mediaBytes(t, "local"), media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			upload, e := files.Begin(f.ctx, media.UploadCommand{OrganizationID: org, ActorID: owner, Name: "source.txt", Size: 3})
			if e != nil {
				t.Fatal(e)
			}
			asset, e := files.UploadBytes(f.ctx, owner, org, upload.ID, strings.NewReader("abc"))
			if e != nil {
				t.Fatal(e)
			}
			asset, e = files.Update(f.ctx, media.Mutation{OrganizationID: org, ActorID: owner, ID: asset.ID, ExpectedGeneration: 1, Visibility: "public"})
			if e != nil {
				t.Fatal(e)
			}
			message, e := chats.Send(f.ctx, chat.MessageCommand{OrganizationID: org, ActorID: owner, GroupID: g.ID, Body: "发布必须明确保存的修订，草稿不能改变公开内容。[来源](asset:" + asset.ID + ")"})
			if e != nil {
				t.Fatal(e)
			}
			work := assembly.NewKnowledgeWork(f.db, nil)
			service := knowledge.New(work)
			failed := knowledge.New(knowledgeFailWork{work})
			d, e := service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "发布规则", Description: "文档的明确版本与发布边界", Aliases: []string{"Release"}, Maintainers: []string{owner, reviewer}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "RELEASE", Description: "不允许抢占已有别名", Maintainers: []string{owner}}); !errors.Is(e, knowledge.ErrConflict) {
				t.Fatal("alias collision", e)
			}
			makeCandidate := func(actor, change, entryID, skillID string) knowledge.CandidateView {
				t.Helper()
				v, e := service.CreateCandidate(f.ctx, knowledge.CandidateCommand{OrganizationID: org, ActorID: actor, DomainID: d.ID, KnowledgeID: entryID, SkillID: skillID, Change: change, Content: knowledge.Content{Conclusion: "发布保存的修订", Evidence: message.ID, Scope: "发布组织文档", Example: "更新草稿不改变公开快照"}, SkillInstruction: "读取固定知识版本，核对当前权限，只执行明确动作。", Sources: []knowledge.Source{{GroupID: g.ID, MessageIDs: []string{message.ID}}}})
				if e != nil {
					t.Fatal(e)
				}
				return v
			}
			c := makeCandidate(owner, "new", "", "")
			if _, e = service.Candidate(f.ctx, knowledge.Query{OrganizationID: org, ActorID: outsider, ID: c.ID}); !errors.Is(e, knowledge.ErrNotFound) {
				t.Fatal("private candidate disclosed", e)
			}
			list, e := service.Candidates(f.ctx, knowledge.Query{OrganizationID: org, ActorID: outsider})
			if e != nil || len(list) != 0 {
				t.Fatal("private candidate enumeration", list, e)
			}
			count := func(table string) int64 {
				t.Helper()
				var n int64
				if e := f.db.Table(table).Count(&n).Error; e != nil {
					t.Fatal(e)
				}
				return n
			}
			beforeDocs := count("content_articles")
			beforeAudits := count("audit_events")
			beforeReferences := count("media_references")
			beforeProvenance := count("knowledge_provenance")
			if count("knowledge_domains") != 1 {
				t.Fatal("alias collision left orphan domain")
			}
			if _, e = failed.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: c.ID, ExpectedVersion: 1, WithSkill: true}); e == nil {
				t.Fatal("audit failure accepted")
			}
			if count("knowledge_entries") != 0 || count("knowledge_versions") != 0 || count("knowledge_skills") != 0 || count("knowledge_skill_versions") != 0 || count("content_articles") != beforeDocs || count("audit_events") != beforeAudits || count("media_references") != beforeReferences || count("knowledge_provenance") != beforeProvenance {
				t.Fatal("partial cross-context commit")
			}
			c, e = service.Candidate(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: c.ID})
			if e != nil || c.Status != "pending" || c.Version != 1 {
				t.Fatal(c, e)
			}
			partial, e := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: c.ID, ExpectedVersion: 1})
			if e != nil {
				t.Fatal(e)
			}
			if !partial.KnowledgeApplied || partial.Status != "pending" || partial.Applied.Knowledge != 1 || partial.Applied.Skill != 0 {
				t.Fatal(partial)
			}
			var documentID string
			if e = work.Within(f.ctx, func(tx knowledge.Transaction) error {
				entry, e := tx.Store.Entry(f.ctx, org, partial.Applied.KnowledgeID)
				if e == nil {
					documentID = entry.Snapshot().DocumentID
				}
				return e
			}); e != nil {
				t.Fatal(e)
			}
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			article, e := docs.Get(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: owner, ID: documentID})
			if e != nil || article.Revision != 1 || article.PublishedRevision != 0 || len(article.SourceGroups) != 1 || article.SourceGroups[0] != g.ID {
				t.Fatal("missing private provenance", article, e)
			}
			if _, e = failed.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: c.ID, ExpectedVersion: partial.Version, WithSkill: true}); e == nil {
				t.Fatal("Skill audit failure accepted")
			}
			if count("knowledge_skills") != 0 || count("knowledge_versions") != 1 {
				t.Fatal("partial Skill commit")
			}
			accepted, e := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: c.ID, ExpectedVersion: partial.Version, WithSkill: true})
			if e != nil {
				t.Fatal(e)
			}
			if accepted.Status != "accepted" || accepted.Applied.Skill != 1 || count("knowledge_versions") != 1 || count("content_articles") != beforeDocs+1 {
				t.Fatal("knowledge applied twice", accepted)
			}
			duplicate := makeCandidate(owner, "duplicate", accepted.Applied.KnowledgeID, accepted.Applied.SkillID)
			if duplicate, e = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: duplicate.ID, ExpectedVersion: 1, WithSkill: true}); e != nil {
				t.Fatal(e)
			}
			if duplicate.Status != "accepted" || count("knowledge_versions") != 1 || count("knowledge_skill_versions") != 1 {
				t.Fatal("duplicate rewrote history", duplicate)
			}
			conflict := makeCandidate(owner, "supplement", accepted.Applied.KnowledgeID, accepted.Applied.SkillID)
			if _, e = docs.Revise(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, ID: article.ID, Title: article.Title, Slug: article.Slug, Body: "independent human edit", Category: article.Category, Visibility: article.Visibility, ExpectedRevision: 1}); e != nil {
				t.Fatal(e)
			}
			if _, e = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: conflict.ID, ExpectedVersion: 1, WithSkill: true}); !errors.Is(e, knowledge.ErrConflict) {
				t.Fatal("independent document overwritten", e)
			}
			conflict, e = service.RecheckCandidate(f.ctx, knowledge.CandidateRecheckCommand{OrganizationID: org, ActorID: owner, ID: conflict.ID, ExpectedVersion: 1, DomainID: d.ID, KnowledgeID: accepted.Applied.KnowledgeID, SkillID: accepted.Applied.SkillID})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: conflict.ID, ExpectedVersion: conflict.Version, WithSkill: true}); !errors.Is(e, knowledge.ErrConflict) {
				t.Fatal("recheck silently merged human edit", e)
			}
			mergedContent := conflict.Content
			mergedContent.Conclusion = "人工合并：保留独立编辑，并明确保存发布修订"
			conflict, e = service.EditCandidate(f.ctx, knowledge.CandidateEditCommand{OrganizationID: org, ActorID: owner, ID: conflict.ID, ExpectedVersion: conflict.Version, Content: &mergedContent})
			if e != nil {
				t.Fatal(e)
			}
			conflict, e = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: conflict.ID, ExpectedVersion: conflict.Version, WithSkill: true})
			if e != nil {
				t.Fatal(e)
			}
			if conflict.Applied.Knowledge != 2 || conflict.Applied.Document != 3 || conflict.Applied.Skill != 2 {
				t.Fatal("manual merge versions", conflict)
			}
			t.Run("read lifecycle feedback and immutable restoration", func(t *testing.T) {
				entry, e := service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: accepted.Applied.KnowledgeID})
				if e != nil || entry.Revision != 2 {
					t.Fatal(entry, e)
				}
				if _, e = service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: outsider, ID: entry.ID}); !errors.Is(e, knowledge.ErrNotFound) {
					t.Fatal("private entry leaked", e)
				}
				derived, e := docs.Create(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, Title: "private group derived document", Slug: "private-ref-" + schemaID(t), Body: "[source](asset:" + asset.ID + ")", Visibility: "organization", SourceGroups: []string{g.ID}})
				if e != nil {
					t.Fatal(e)
				}
				refs, e := files.References(f.ctx, outsider, org, asset.ID)
				if e != nil {
					t.Fatal(e)
				}
				for _, r := range refs {
					if r.Kind == "knowledge" || r.Kind == "knowledge-candidate" || r.Kind == "skill" || (r.Kind == "article" && r.ConsumerID == derived.ID) {
						t.Fatal("hidden reference ID or title leaked", r)
					}
				}
				visible, e := files.References(f.ctx, owner, org, asset.ID)
				if e != nil {
					t.Fatal(e)
				}
				seenKnowledge := false
				for _, r := range visible {
					if r.Kind == "knowledge" {
						seenKnowledge = true
					}
				}
				if !seenKnowledge {
					t.Fatal("authorized knowledge reference missing")
				}
				hidden, e := service.Entries(f.ctx, knowledge.Query{OrganizationID: org, ActorID: outsider})
				if e != nil || len(hidden) != 0 {
					t.Fatal("private entry enumerated", hidden, e)
				}
				found, e := service.Entries(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, Search: "人工合并"})
				if e != nil || len(found) != 1 {
					t.Fatal("content search", found, e)
				}
				versions, e := service.Versions(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: entry.ID, Limit: 1})
				if e != nil || len(versions) != 1 || versions[0].Version != 2 {
					t.Fatal("history pagination", versions, e)
				}
				stopped, e := service.SetEntryStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, ExpectedVersion: entry.Version, Status: "disabled"})
				if e != nil {
					t.Fatal(e)
				}
				if _, e = service.SetEntryStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, ExpectedVersion: entry.Version, Status: "active"}); !errors.Is(e, knowledge.ErrConflict) {
					t.Fatal("status CAS", e)
				}
				entry, e = service.SetEntryStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, ExpectedVersion: stopped.Version, Status: "active"})
				if e != nil {
					t.Fatal(e)
				}
				doc, e := docs.Get(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: owner, ID: entry.DocumentID})
				if e != nil {
					t.Fatal(e)
				}
				restore := knowledge.RestoreCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, ExpectedVersion: entry.Version, Revision: 1, ExpectedDocumentRevision: doc.Revision, ExpectedDocumentVersion: doc.Version}
				before := count("knowledge_versions")
				if _, e = failed.RestoreEntry(f.ctx, restore); e == nil || count("knowledge_versions") != before {
					t.Fatal("failed restore left revision", e)
				}
				entry, e = service.RestoreEntry(f.ctx, restore)
				if e != nil || entry.Revision != 3 || entry.DocumentRevision != 4 || entry.Content.Conclusion == mergedContent.Conclusion {
					t.Fatal("restore did not append old content", entry, e)
				}
				all, e := service.Versions(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: entry.ID})
				if e != nil || len(all) != 3 || all[1].Content.Conclusion != mergedContent.Conclusion {
					t.Fatal("history mutated", all, e)
				}
				skill, e := service.Skill(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: accepted.Applied.SkillID})
				if e != nil {
					t.Fatal(e)
				}
				if _, e = service.Skill(f.ctx, knowledge.Query{OrganizationID: org, ActorID: outsider, ID: skill.ID}); !errors.Is(e, knowledge.ErrNotFound) {
					t.Fatal("private skill leaked", e)
				}
				skill, e = service.SaveSkill(f.ctx, knowledge.SkillCommand{OrganizationID: org, ActorID: owner, ID: skill.ID, DomainID: skill.DomainID, ExpectedVersion: skill.Version, Name: skill.Name, Description: skill.Description, Instruction: "遵循新的人类明确步骤，不扩权。", Knowledge: []knowledge.Pin{{ID: entry.ID, Version: entry.Revision}}})
				if e != nil || skill.Revision != 3 {
					t.Fatal(skill, e)
				}
				skill, e = service.RestoreSkill(f.ctx, knowledge.RestoreCommand{OrganizationID: org, ActorID: owner, ID: skill.ID, ExpectedVersion: skill.Version, Revision: 1})
				if e != nil || skill.Revision != 4 || skill.Knowledge[0].Version != 1 {
					t.Fatal("skill restore repointed history", skill, e)
				}
				history, e := service.SkillVersions(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: skill.ID})
				if e != nil || len(history) != 4 || history[1].Instruction != "遵循新的人类明确步骤，不扩权。" {
					t.Fatal("skill history", history, e)
				}
				skill, e = service.SetSkillStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: skill.ID, ExpectedVersion: skill.Version, Status: "disabled"})
				if e != nil {
					t.Fatal(e)
				}
				skill, e = service.SetSkillStatus(f.ctx, knowledge.StatusCommand{OrganizationID: org, ActorID: owner, ID: skill.ID, ExpectedVersion: skill.Version, Status: "active"})
				if e != nil || skill.Revision != 4 {
					t.Fatal(skill, e)
				}
				vote := knowledge.FeedbackCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, Revision: entry.Revision, Helpful: true}
				first, e := service.Feedback(f.ctx, vote)
				if e != nil {
					t.Fatal(e)
				}
				second, e := service.Feedback(f.ctx, vote)
				if e != nil || first.ID != second.ID {
					t.Fatal("feedback duplicated", first, second, e)
				}
				entry, e = service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: entry.ID})
				if e != nil || entry.Helpful != 1 {
					t.Fatal("helpful count", entry, e)
				}
				beforeCandidates := count("knowledge_candidates")
				beforeFeedback := count("knowledge_feedback")
				correction := knowledge.FeedbackCommand{OrganizationID: org, ActorID: owner, ID: entry.ID, Revision: entry.Revision, Reason: "需要人工核对发布步骤。", SkillID: skill.ID}
				if _, e = failed.Feedback(f.ctx, correction); e == nil || count("knowledge_candidates") != beforeCandidates || count("knowledge_feedback") != beforeFeedback {
					t.Fatal("feedback partially committed", e)
				}
				report, e := service.Feedback(f.ctx, correction)
				if e != nil || report.CandidateID == "" {
					t.Fatal(report, e)
				}
				candidate, e := service.Candidate(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: report.CandidateID})
				if e != nil || candidate.Status != "pending" || candidate.Change != "correction" {
					t.Fatal(candidate, e)
				}
				current, e := service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: entry.ID})
				if e != nil || current.Revision != entry.Revision {
					t.Fatal("feedback changed formal version", current, e)
				}
			})
			rejected := makeCandidate(owner, "new", "", "")
			if _, e = failed.RejectCandidate(f.ctx, knowledge.CandidateRejectCommand{OrganizationID: org, ActorID: owner, ID: rejected.ID, ExpectedVersion: 1, Reason: "证据需要补充"}); e == nil {
				t.Fatal("failed audit committed rejection")
			}
			rejected, e = service.RejectCandidate(f.ctx, knowledge.CandidateRejectCommand{OrganizationID: org, ActorID: owner, ID: rejected.ID, ExpectedVersion: 1, Reason: "证据需要补充"})
			if e != nil || rejected.Status != "rejected" {
				t.Fatal(rejected, e)
			}
			fresh := makeCandidate(owner, "new", "", "")
			var wg sync.WaitGroup
			results := make(chan error, 2)
			for _, actor := range []string{owner, reviewer} {
				wg.Go(func() {
					_, e := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: actor, ID: fresh.ID, ExpectedVersion: 1, WithSkill: true})
					results <- e
				})
			}
			wg.Wait()
			close(results)
			successes, conflicts := 0, 0
			for e := range results {
				if e == nil {
					successes++
				} else if errors.Is(e, knowledge.ErrConflict) {
					conflicts++
				} else {
					t.Fatal("unexpected review failure", e)
				}
			}
			if successes != 1 || conflicts != 1 {
				t.Fatal("two decisions committed", successes, conflicts)
			}
			revoked := makeCandidate(reviewer, "new", "", "")
			g, e = chats.SaveGroup(f.ctx, chat.GroupCommand{OrganizationID: org, ActorID: owner, ID: g.ID, ExpectedVersion: g.Version, Name: g.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: revoked.ID, ExpectedVersion: 1, WithSkill: true}); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("reviewer substituted for revoked initiator", e)
			}
		})
	}
}
