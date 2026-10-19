package assembly_test

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediainfra "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"testing"
	"time"
)

func TestCollaborationHumanSendPinnedReferencesAndAuditRollback(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			work := assembly.NewCollaborationWork(f.db, nil)
			s := app.New(work)
			group, e := s.SaveGroup(f.ctx, app.GroupCommand{OrganizationID: org, ActorID: owner, Name: "Real send", Participants: []app.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			docs := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			doc, e := docs.Create(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, Title: "Fixed source", Slug: "fixed-" + schemaID(t), Body: "first immutable body", Visibility: "organization", SourceGroups: []string{group.ID}})
			if e != nil {
				t.Fatal(e)
			}
			doc, e = docs.Revise(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, ID: doc.ID, Title: doc.Title, Slug: doc.Slug, Body: "second body", Visibility: doc.Visibility, ExpectedRevision: doc.Revision})
			if e != nil {
				t.Fatal(e)
			}
			pinned, e := docs.ReadDocument(f.ctx, contracts.DocumentRequest{OrganizationID: org, ActorID: owner, ID: doc.ID, Revision: 1})
			if e != nil || pinned.Body != "first immutable body" || len(pinned.SourceGroups) != 1 {
				t.Fatal(pinned, e)
			}
			blobs, e := mediainfra.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			t.Cleanup(func() { _ = blobs.Close() })
			files, e := media.New(assembly.NewMediaWork(f.db, nil), blobs, media.Limits{MaxFileBytes: 100, QuotaBytes: 1000, UploadTimeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			u, e := files.Begin(f.ctx, media.UploadCommand{ActorID: owner, OrganizationID: org, Name: "shared.txt", Size: 3})
			if e != nil {
				t.Fatal(e)
			}
			asset, e := files.UploadBytes(f.ctx, owner, org, u.ID, strings.NewReader("abc"))
			if e != nil {
				t.Fatal(e)
			}
			asset, e = files.Update(f.ctx, media.Mutation{ActorID: owner, OrganizationID: org, ID: asset.ID, ExpectedGeneration: asset.Generation, Visibility: "public"})
			if e != nil {
				t.Fatal(e)
			}
			c := app.MessageCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Body: "refer to fixed revision", References: []app.Reference{{Kind: "document", ID: doc.ID, Revision: 1}, {Kind: "file", ID: asset.ID}}, Mentions: []app.Participant{{Kind: "human", ID: owner}}}
			failed := app.New(collabFailedWork{work})
			if out, e := failed.Send(f.ctx, c); e == nil || out.ID != "" {
				t.Fatal("uncommitted message escaped", out, e)
			}
			q := app.Query{OrganizationID: org, ActorID: owner, GroupID: group.ID}
			g, e := s.Group(f.ctx, q)
			if e != nil || g.LastSequence != 0 {
				t.Fatal("failed audit advanced sequence", g, e)
			}
			m, e := s.Send(f.ctx, c)
			if e != nil || m.Sequence != 1 || m.References[0].Revision != 1 || len(m.SourceGroups) != 1 {
				t.Fatal(m, e)
			}
			refs, e := files.References(f.ctx, owner, org, asset.ID)
			if e != nil || len(refs) != 1 || refs[0].Title != group.Name {
				t.Fatal("readable message reference missing", refs, e)
			}
			account := f.account(t, "outside-ref@example.com")
			outsider := string(account.Snapshot().ID)
			membership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), outsider, orgdomain.RoleAdmin)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, membership); e != nil {
				t.Fatal(e)
			}
			refs, e = files.References(f.ctx, outsider, org, asset.ID)
			if e != nil || len(refs) != 0 {
				t.Fatal("public asset leaked private group references", refs, e)
			}
			c.ReplyToID = m.ID
			c.Body = "human reply"
			reply, e := s.Send(f.ctx, c)
			if e != nil || reply.Sequence != 2 || reply.ReplyToID != m.ID {
				t.Fatal(reply, e)
			}
			c.References[0].Revision = 999
			if _, e = s.Send(f.ctx, c); !errors.Is(e, app.ErrNotFound) {
				t.Fatal("nonexistent pinned source accepted", e)
			}
			rows, e := s.Messages(f.ctx, q)
			if e != nil || len(rows) != 2 {
				t.Fatal(rows, e)
			}
			pinCommand := app.GroupReferencesCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, ExpectedVersion: g.Version, References: []app.Reference{{Kind: "document", ID: doc.ID, Revision: 1}, {Kind: "file", ID: asset.ID}}}
			baseline, e := files.References(f.ctx, owner, org, asset.ID)
			if e != nil {
				t.Fatal(e)
			}
			if v, e := failed.SetGroupReferences(f.ctx, pinCommand); e == nil || v.ID != "" {
				t.Fatal("failed pin audit escaped", v, e)
			}
			unchanged, e := s.Group(f.ctx, q)
			if e != nil || unchanged.Version != g.Version || len(unchanged.References) != 0 {
				t.Fatal("pins partially committed", unchanged, e)
			}
			set, e := s.SetGroupReferences(f.ctx, pinCommand)
			if e != nil || len(set.References) != 2 || set.References[0].Revision != 1 {
				t.Fatal(set, e)
			}
			refs, e = files.References(f.ctx, owner, org, asset.ID)
			if e != nil || len(refs) != len(baseline)+1 {
				t.Fatal("pin reference not atomic", refs, e)
			}
			refs, e = files.References(f.ctx, outsider, org, asset.ID)
			if e != nil || len(refs) != 0 {
				t.Fatal("pinned group title leaked", refs, e)
			}
			if _, e = s.SetGroupReferences(f.ctx, pinCommand); !errors.Is(e, app.ErrConflict) {
				t.Fatal("stale pins overwrote new state", e)
			}
			pinCommand.ExpectedVersion = set.Version
			pinCommand.References = nil
			if _, e = s.SetGroupReferences(f.ctx, pinCommand); e != nil {
				t.Fatal(e)
			}
			refs, e = files.References(f.ctx, owner, org, asset.ID)
			if e != nil || len(refs) != len(baseline) {
				t.Fatal("clearing pins removed unrelated references", refs, e)
			}
			c.References = nil
			c.Mentions = []app.Participant{{ID: schemaID(t), Kind: "agent"}}
			if _, e = s.Send(f.ctx, c); !errors.Is(e, app.ErrInvalid) {
				t.Fatal("unknown Agent admitted to reply queue", e)
			}
		})
	}
}
