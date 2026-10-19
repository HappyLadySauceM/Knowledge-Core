package assembly_test

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"testing"
	"time"
)

func TestKnowledgeCrossGroupSourcesPreserveActualDocumentAudience(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		for _, tc := range []struct {
			name, visibility             string
			secondReader, admin, allowed bool
			privateEvidence              string
		}{
			{"same-organizational-readers", "organization", true, false, true, ""},
			{"narrowing-organizational-readers", "organization", false, false, false, ""},
			{"private-ordinary-is-not-reader", "private", false, false, true, ""},
			{"private-administrator-is-reader", "private", false, true, false, ""},
			{"private-document-evidence", "organization", true, false, false, "document"},
			{"private-file-evidence", "organization", true, false, false, "file"},
		} {
			t.Run(backend+"/"+tc.name, func(t *testing.T) {
				f := organizationFixture(t, backend)
				org, owner := organizationOwner(t, f)
				reader := string(f.account(t, "source-reader@example.com").Snapshot().ID)
				role := orgdomain.Role(orgdomain.RoleMember)
				if tc.admin {
					role = orgdomain.RoleAdmin
				}
				m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), reader, role)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
					t.Fatal(e)
				}
				chats := chat.New(assembly.NewCollaborationWork(f.db, nil))
				participants := []chat.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}
				a, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Original readership", Participants: participants})
				if e != nil {
					t.Fatal(e)
				}
				nextParticipants := participants
				if !tc.secondReader {
					nextParticipants = participants[:1]
				}
				b, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Additional evidence", Participants: nextParticipants})
				if e != nil {
					t.Fatal(e)
				}
				first, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: a.ID, Body: "Initial verified conclusion"})
				if e != nil {
					t.Fatal(e)
				}
				var refs []chat.Reference
				if tc.privateEvidence == "document" {
					doc, e := content.New(assembly.NewContentWork(f.db, nil), nil).Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Private evidence", Slug: "private-evidence", Body: "must not narrow old readers", Visibility: "private"})
					if e != nil {
						t.Fatal(e)
					}
					refs = []chat.Reference{{Kind: "document", ID: doc.ID, Revision: doc.Revision}}
				}
				if tc.privateEvidence == "file" {
					files, e := media.New(assembly.NewMediaWork(f.db, nil), mediaBytes(t, "local"), media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute})
					if e != nil {
						t.Fatal(e)
					}
					upload, e := files.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "evidence.txt", Size: 7})
					if e != nil {
						t.Fatal(e)
					}
					asset, e := files.UploadBytes(f.ctx, owner, org, upload.ID, strings.NewReader("private"))
					if e != nil {
						t.Fatal(e)
					}
					refs = []chat.Reference{{Kind: "file", ID: asset.ID}}
				}
				second, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: b.ID, Body: "Supplementary evidence", References: refs})
				if e != nil {
					t.Fatal(e)
				}
				knows := knowledge.New(assembly.NewKnowledgeWork(f.db, nil))
				d, e := knows.SaveDomain(f.ctx, knowledge.DomainCommand{ActorID: owner, OrganizationID: org, Name: "Compatible source audience", Description: "Preserve the document's actual readership", Maintainers: []string{owner}})
				if e != nil {
					t.Fatal(e)
				}
				initial, e := knows.CreateCandidate(f.ctx, knowledge.CandidateCommand{ActorID: owner, OrganizationID: org, DomainID: d.ID, Change: "new", Content: knowledge.Content{Conclusion: "Initial verified conclusion", Evidence: "Initial message", Scope: "Explicit draft", Example: "Example"}, Sources: []knowledge.Source{{GroupID: a.ID, MessageIDs: []string{first.ID}}}})
				if e != nil {
					t.Fatal(e)
				}
				initial, e = knows.Approve(f.ctx, knowledge.ReviewCommand{ActorID: owner, OrganizationID: org, ID: initial.ID, ExpectedVersion: initial.Version})
				if e != nil {
					t.Fatal(e)
				}
				entry, e := knows.Entry(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: initial.Applied.KnowledgeID})
				if e != nil {
					t.Fatal(e)
				}
				docs := content.New(assembly.NewContentWork(f.db, nil), nil)
				before, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: entry.DocumentID})
				if e != nil {
					t.Fatal(e)
				}
				if tc.visibility == "organization" {
					before, e = docs.Revise(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, ID: before.ID, Title: before.Title, Slug: before.Slug, Body: before.Body, Category: before.Category, Tags: before.Tags, Visibility: "organization", ExpectedRevision: before.Revision})
					if e != nil {
						t.Fatal(e)
					}
				}
				candidate, e := knows.CreateCandidate(f.ctx, knowledge.CandidateCommand{ActorID: owner, OrganizationID: org, DomainID: d.ID, KnowledgeID: entry.ID, Change: "supplement", Content: knowledge.Content{Conclusion: "Supplemented conclusion", Evidence: "Both observations", Scope: "Explicit draft", Example: "Example"}, Sources: []knowledge.Source{{GroupID: b.ID, MessageIDs: []string{second.ID}}}})
				if e != nil {
					t.Fatal(e)
				}
				// Visibility edits are independent Article edits and require a reviewed explicit merge, not a recheck.
				// 可见性修改属于独立 Article 编辑，必须显式整理候选，不能用重新核对冒充合并。
				if tc.visibility == "organization" {
					body := candidate.Content
					candidate, e = knows.EditCandidate(f.ctx, knowledge.CandidateEditCommand{ActorID: owner, OrganizationID: org, ID: candidate.ID, ExpectedVersion: candidate.Version, Content: &body})
					if e != nil {
						t.Fatal(e)
					}
				}
				if tc.allowed {
					failed := knowledge.New(knowledgeFailWork{base: assembly.NewKnowledgeWork(f.db, nil)})
					if _, e = failed.Approve(f.ctx, knowledge.ReviewCommand{ActorID: owner, OrganizationID: org, ID: candidate.ID, ExpectedVersion: candidate.Version}); e == nil {
						t.Fatal("audit failure accepted compatible source")
					}
					unchanged, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: entry.DocumentID})
					if e != nil || unchanged.Revision != before.Revision || len(unchanged.SourceGroups) != 1 || unchanged.Body != before.Body {
						t.Fatal("compatible merge partially committed", unchanged, e)
					}
					pending, e := knows.Candidate(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: candidate.ID})
					if e != nil || pending.KnowledgeApplied || pending.Version != candidate.Version {
						t.Fatal("decision survived rollback", pending, e)
					}
				}
				result, e := knows.Approve(f.ctx, knowledge.ReviewCommand{ActorID: owner, OrganizationID: org, ID: candidate.ID, ExpectedVersion: candidate.Version})
				after, readErr := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: entry.DocumentID})
				if readErr != nil {
					t.Fatal(readErr)
				}
				if tc.allowed {
					if e != nil || result.Status != "pending" || !result.KnowledgeApplied || result.Applied.Knowledge != 2 || after.Revision != before.Revision+1 || len(after.SourceGroups) != 2 {
						t.Fatal("compatible sources not atomically applied", result, after, e)
					}
				} else {
					if !errors.Is(e, knowledge.ErrForbidden) || after.Revision != before.Revision || after.Body != before.Body || len(after.SourceGroups) != 1 {
						t.Fatal("reader silently lost or partially applied", after, e)
					}
					pending, e := knows.Candidate(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: candidate.ID})
					if e != nil || pending.Status != "pending" || pending.Version != candidate.Version {
						t.Fatal("incompatible candidate lost", pending, e)
					}
				}
				if tc.name == "private-administrator-is-reader" {
					original, e := knows.CreateCandidate(f.ctx, knowledge.CandidateCommand{ActorID: reader, OrganizationID: org, DomainID: d.ID, KnowledgeID: entry.ID, Change: "supplement", Content: knowledge.Content{Conclusion: "Original administrator proposal", Evidence: "Initial message", Scope: "Explicit draft", Example: "Example"}, Sources: []knowledge.Source{{GroupID: a.ID, MessageIDs: []string{first.ID}}}})
					if e != nil {
						t.Fatal(e)
					}
					if e = f.organization.UpdateMember(f.ctx, organization.MemberCommand{ActorID: owner, OrganizationID: org, MembershipID: string(m.Snapshot().ID), Role: "member", Status: "active"}); e != nil {
						t.Fatal(e)
					}
					if _, e = knows.Approve(f.ctx, knowledge.ReviewCommand{ActorID: owner, OrganizationID: org, ID: original.ID, ExpectedVersion: original.Version}); !errors.Is(e, knowledge.ErrForbidden) {
						t.Fatal("reviewer replaced original document authority", e)
					}
				}
				if _, e = chats.GroupReaders(f.ctx, collaboration.AccessRequest{OrganizationID: org, ActorID: reader, GroupIDs: []string{b.ID}}); !tc.secondReader && e == nil {
					t.Fatal("private participant intersection exposed")
				}
			})
		}
	}
}
