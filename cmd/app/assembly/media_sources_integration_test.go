package assembly_test

import (
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	bytes "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"testing"
	"time"
)

func TestMediaPrivateSourceReadReplacementAndRevocation(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			newAdmin := func(email string) string {
				a := f.account(t, email)
				id := string(a.Snapshot().ID)
				m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), id, orgdomain.RoleAdmin)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
					t.Fatal(e)
				}
				return id
			}
			reader := newAdmin("source-reader@example.com")
			outsider := newAdmin("source-outsider@example.com")
			groups := collaboration.New(assembly.NewCollaborationWork(f.db, nil))
			command := collaboration.GroupCommand{OrganizationID: org, ActorID: owner, Name: "Source group", Participants: []collaboration.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}}
			group, e := groups.SaveGroup(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			blob, e := bytes.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blob.Close()
			work := assembly.NewMediaWork(f.db, nil)
			service, e := media.New(work, blob, media.Limits{MaxFileBytes: 100, QuotaBytes: 1000, UploadTimeout: time.Second})
			if e != nil {
				t.Fatal(e)
			}
			upload, e := service.Begin(f.ctx, media.UploadCommand{OrganizationID: org, ActorID: owner, Name: "private.txt", Size: 3, SourceGroups: []string{group.ID}})
			if e != nil {
				t.Fatal(e)
			}
			asset, e := service.UploadBytes(f.ctx, owner, org, upload.ID, strings.NewReader("old"))
			if e != nil || len(asset.SourceGroups) != 1 {
				t.Fatal("source not registered", asset, e)
			}
			if _, e = service.Get(f.ctx, reader, org, asset.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = service.Get(f.ctx, outsider, org, asset.ID); !errors.Is(e, media.ErrNotFound) {
				t.Fatal("administrator bypassed source restriction", e)
			}
			if items, e := service.List(f.ctx, media.Query{ActorID: outsider, OrganizationID: org}); e != nil || len(items) != 0 {
				t.Fatal("source name leaked in list", items, e)
			}
			if _, stream, e := service.Open(f.ctx, "", "", asset.ID, true); !errors.Is(e, media.ErrNotFound) {
				if stream != nil {
					stream.Close()
				}
				t.Fatal("private source bytes public", e)
			}
			if _, e = service.Update(f.ctx, media.Mutation{OrganizationID: org, ActorID: owner, ID: asset.ID, Visibility: "public", ExpectedGeneration: asset.Generation}); !errors.Is(e, media.ErrForbidden) {
				t.Fatal("source asset became public", e)
			}
			documents := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			doc, e := documents.Create(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, Title: "Inherited source", Slug: "derived-" + schemaID(t), Body: "[private file](asset:" + asset.ID + ")", Visibility: "organization"})
			if e != nil || len(doc.SourceGroups) != 1 {
				t.Fatal("document did not inherit attachment source", doc, e)
			}
			if _, e = documents.Get(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: outsider, ID: doc.ID}); !errors.Is(e, content.ErrNotFound) {
				t.Fatal("source document title exposed", e)
			}
			if rows, e := documents.List(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: outsider}); e != nil || len(rows) != 0 {
				t.Fatal("source document listed", rows, e)
			}
			if e = documents.Publish(f.ctx, content.PublishCommand{OrganizationID: org, ActorID: owner, ID: doc.ID, ExpectedRevision: doc.Revision}); !errors.Is(e, content.ErrForbidden) {
				t.Fatal("group source published", e)
			}
			doc, e = documents.Revise(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, ID: doc.ID, ExpectedRevision: doc.Revision, Title: doc.Title, Slug: doc.Slug, Body: "source link removed", Visibility: doc.Visibility})
			if e != nil || len(doc.SourceGroups) != 1 {
				t.Fatal("editing erased inherited source", doc, e)
			}
			pinned, e := documents.ReadDocument(f.ctx, contentcontracts.DocumentRequest{ActorID: owner, OrganizationID: org, ID: doc.ID, Revision: 1})
			if e != nil || len(pinned.SourceGroups) != 1 || pinned.Body != "[private file](asset:"+asset.ID+")" {
				t.Fatal("pinned contract lost immutable content or source", pinned, e)
			}
			base, e := documents.Create(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, Title: "Public before private proposal", Slug: "snapshot-" + schemaID(t), Body: "original public body", Visibility: "organization"})
			if e != nil {
				t.Fatal(e)
			}
			if e = documents.Publish(f.ctx, content.PublishCommand{OrganizationID: org, ActorID: owner, ID: base.ID, ExpectedRevision: base.Revision}); e != nil {
				t.Fatal(e)
			}
			proposal, e := documents.Propose(f.ctx, content.ProposalCommand{OrganizationID: org, ActorID: owner, ArticleID: base.ID, Title: "Private proposal", Body: "group-only text", BaseRevision: base.Revision, SourceGroups: []string{group.ID}})
			if e != nil {
				t.Fatal(e)
			}
			if rows, e := documents.Proposals(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: outsider, ID: base.ID}); e != nil || len(rows) != 0 {
				t.Fatal("private proposal exposed", rows, e)
			}
			if _, e = documents.AcceptProposal(f.ctx, content.ProposalCommand{OrganizationID: org, ActorID: outsider, ArticleID: base.ID, ID: proposal.ID}); !errors.Is(e, content.ErrNotFound) {
				t.Fatal("administrator accepted unreadable source proposal", e)
			}
			accepted, e := documents.AcceptProposal(f.ctx, content.ProposalCommand{OrganizationID: org, ActorID: owner, ArticleID: base.ID, ID: proposal.ID})
			if e != nil || len(accepted.SourceGroups) != 1 {
				t.Fatal("accepted proposal dropped source", accepted, e)
			}
			published, e := documents.PublishedBySlug(f.ctx, base.Slug)
			if e != nil || published.Body != "original public body" {
				t.Fatal("private draft changed public snapshot", published, e)
			}
			if e = documents.Publish(f.ctx, content.PublishCommand{OrganizationID: org, ActorID: owner, ID: base.ID, ExpectedRevision: accepted.Revision}); !errors.Is(e, content.ErrForbidden) {
				t.Fatal("group proposal published", e)
			}
			replacement, e := service.Begin(f.ctx, media.UploadCommand{OrganizationID: org, ActorID: reader, AssetID: asset.ID, Name: "replacement.txt", Size: 3, ExpectedGeneration: asset.Generation})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.StageUpload(f.ctx, reader, org, replacement.ID, strings.NewReader("new")); e != nil {
				t.Fatal(e)
			}
			command.ID = group.ID
			command.ExpectedVersion = group.Version
			command.Participants = []collaboration.Participant{{ID: owner, Kind: "human"}}
			if _, e = groups.SaveGroup(f.ctx, command); e != nil {
				t.Fatal(e)
			}
			if _, e = service.CommitUpload(f.ctx, reader, org, replacement.ID); !errors.Is(e, media.ErrNotFound) {
				t.Fatal("revoked writer committed staged bytes", e)
			}
			if e = service.CancelUpload(f.ctx, reader, org, replacement.ID); e != nil {
				t.Fatal(e)
			}
			if _, e = documents.Revisions(f.ctx, content.ArticleQuery{OrganizationID: org, ActorID: reader, ID: doc.ID}); !errors.Is(e, content.ErrNotFound) {
				t.Fatal("revoked reader read source history", e)
			}
			current, e := service.Get(f.ctx, owner, org, asset.ID)
			if e != nil || current.Generation != asset.Generation || current.Digest != asset.Digest {
				t.Fatal("failed replacement changed pointer", current, e)
			}
			if _, e = service.Get(f.ctx, reader, org, asset.ID); !errors.Is(e, media.ErrNotFound) {
				t.Fatal("removed group member read metadata", e)
			}
			if _, stream, e := service.Open(f.ctx, reader, org, asset.ID, false); !errors.Is(e, media.ErrNotFound) {
				if stream != nil {
					stream.Close()
				}
				t.Fatal("removed group member read bytes", e)
			}
			replacement, e = service.Begin(f.ctx, media.UploadCommand{OrganizationID: org, ActorID: owner, AssetID: asset.ID, Name: "renamed.txt", Size: 3, ExpectedGeneration: current.Generation})
			if e != nil {
				t.Fatal(e)
			}
			current, e = service.UploadBytes(f.ctx, owner, org, replacement.ID, strings.NewReader("new"))
			if e != nil || len(current.SourceGroups) != 1 || current.SourceGroups[0] != group.ID {
				t.Fatal("replacement erased provenance", current, e)
			}
			if _, e = service.Update(f.ctx, media.Mutation{OrganizationID: org, ActorID: owner, ID: asset.ID, Visibility: "public", ExpectedGeneration: current.Generation}); !errors.Is(e, media.ErrForbidden) {
				t.Fatal("replacement laundered source", e)
			}
		})
	}
}
