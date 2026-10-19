package assembly_test

import (
	"errors"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
)

// TestPublicListingsRejectAndHideSourcedRevisions proves publications carrying group sources
// are refused at publish time, and the listing guard still hides any publication whose
// provenance records a source as defense in depth.
// TestPublicListingsRejectAndHideSourcedRevisions 证明携带群来源的发布在发布时被拒绝，
// 且公开列表守卫仍会隐藏任何来源被登记的发布，作为纵深防御。
func TestPublicListingsRejectAndHideSourcedRevisions(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil, 20))
			group, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Sourced publishing", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			documents := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			open, e := documents.Create(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, Title: "Open publication", Slug: "open-" + schemaID(t), Body: "public facts", Visibility: "organization"})
			if e != nil {
				t.Fatal(e)
			}
			if e = documents.Publish(f.ctx, content.PublishCommand{OrganizationID: org, ActorID: owner, ID: open.ID, ExpectedRevision: open.Revision}); e != nil {
				t.Fatal(e)
			}
			// A revision that carries group sources cannot become public.
			// 携带群来源的修订不能变成公开内容。
			if _, e = documents.Revise(f.ctx, content.ArticleCommand{OrganizationID: org, ActorID: owner, ID: open.ID, Title: "Open publication", Slug: open.Slug, Body: "secret group facts", Visibility: "organization", ExpectedRevision: open.Revision, SourceGroups: []string{group.ID}}); e != nil {
				t.Fatal(e)
			}
			if e = documents.Publish(f.ctx, content.PublishCommand{OrganizationID: org, ActorID: owner, ID: open.ID, ExpectedRevision: open.Revision + 1}); !errors.Is(e, content.ErrForbidden) {
				t.Fatal("sourced revision was published", e)
			}
			public, e := documents.Published(f.ctx, "", 0, 20)
			if e != nil || len(public) != 1 || public[0].Body != "public facts" {
				t.Fatal("public snapshot changed", public, e)
			}
			// Defense in depth: a recorded source on the published revision hides it from
			// every public listing and permalink.
			// 纵深防御：已发布修订上登记的来源会将其从所有公开列表与永久链接隐藏。
			if e = f.db.Exec("INSERT INTO content_provenance (organization_id, article_id, slot, group_id) VALUES (?, ?, 'published', ?)", org, open.ID, group.ID).Error; e != nil {
				t.Fatal(e)
			}
			if rows, e := documents.Published(f.ctx, "", 0, 20); e != nil || len(rows) != 0 {
				t.Fatal("sourced publication stayed public", rows, e)
			}
			if _, e = documents.PublishedBySlug(f.ctx, open.Slug); !errors.Is(e, content.ErrNotFound) {
				t.Fatal("sourced permalink resolved publicly", e)
			}
		})
	}
}
