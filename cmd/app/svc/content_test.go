package svc

import (
	"context"
	"errors"
	"testing"

	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

// TestArticlePublicationAndProposalConflicts verifies that draft edits never replace a published snapshot.
// TestArticlePublicationAndProposalConflicts 验证草稿修改不会覆盖发布快照。
func TestArticlePublicationAndProposalConflicts(t *testing.T) {
	service := sqliteService(t)
	ctx := context.Background()
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	command := content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "First", Slug: "first", Body: "Published body", Visibility: "private"}
	article, err := service.Content.Create(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	posts, err := service.Content.Published(ctx, "", 0, 20)
	if err != nil || len(posts) != 0 {
		t.Fatal(posts, err)
	}
	publication := content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: 1}
	if err = service.Content.Publish(ctx, publication); err != nil {
		t.Fatal(err)
	}
	command.ID = article.ID
	command.ExpectedRevision = 1
	command.Title = "New draft"
	command.Body = "Private new draft"
	article, err = service.Content.Revise(ctx, command)
	if err != nil || article.Revision != 2 {
		t.Fatal(article, err)
	}
	published, err := service.Content.PublishedBySlug(ctx, "first")
	if err != nil || published.Body != "Published body" || published.Revision != 1 {
		t.Fatal(published, err)
	}
	if _, err = service.Content.Revise(ctx, command); !errors.Is(err, content.ErrConflict) {
		t.Fatal("stale update accepted", err)
	}
	proposal, err := service.Content.Propose(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, Title: "Proposed", Body: "Proposal body", BaseRevision: 2})
	if err != nil {
		t.Fatal(err)
	}
	command.ExpectedRevision = 2
	command.Body = "Next draft"
	article, err = service.Content.Revise(ctx, command)
	if err != nil {
		t.Fatal(err)
	}
	review := content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, ID: proposal.ID}
	if _, err = service.Content.AcceptProposal(ctx, review); !errors.Is(err, content.ErrConflict) {
		t.Fatal("stale proposal accepted", err)
	}
	proposals, err := service.Content.Proposals(ctx, content.ArticleQuery{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID})
	if err != nil || len(proposals) != 1 || proposals[0].Status != "pending" {
		t.Fatal(proposals, err)
	}
	proposal, err = service.Content.Propose(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, Title: "Accepted", Body: "New final body", BaseRevision: 3})
	if err != nil {
		t.Fatal(err)
	}
	review.ID = proposal.ID
	article, err = service.Content.AcceptProposal(ctx, review)
	if err != nil || article.Revision != 4 {
		t.Fatal(article, err)
	}
	if _, err = service.Content.AcceptProposal(ctx, review); !errors.Is(err, content.ErrConflict) {
		t.Fatal("proposal consumed twice", err)
	}
	publication.ExpectedRevision = 4
	if err = service.Content.Publish(ctx, publication); err != nil {
		t.Fatal(err)
	}
	published, err = service.Content.PublishedBySlug(ctx, "first")
	if err != nil || published.Body != "New final body" {
		t.Fatal(published, err)
	}
	if err = service.Content.Unpublish(ctx, publication); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Content.PublishedBySlug(ctx, "first"); !errors.Is(err, content.ErrNotFound) {
		t.Fatal("withdrawn post remained public", err)
	}
}

func TestPrivateArticlesRejectOtherMembers(t *testing.T) {
	service := sqliteService(t)
	ctx := context.Background()
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	user, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	memberID, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	member, err := organization.NewMembership(organization.MembershipID(memberID), organization.OrganizationID(owner.OrganizationID), user, organization.RoleMember)
	if err != nil {
		t.Fatal(err)
	}
	if err = orginfra.NewStore(service.DB).InsertMembership(ctx, member); err != nil {
		t.Fatal(err)
	}
	article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "Private", Slug: "private", Visibility: "private"})
	if err != nil {
		t.Fatal(err)
	}
	query := content.ArticleQuery{ActorID: user, OrganizationID: owner.OrganizationID, ID: article.ID}
	if _, err = service.Content.Get(ctx, query); !errors.Is(err, content.ErrForbidden) {
		t.Fatal("private content exposed", err)
	}
	rows, err := service.Content.List(ctx, query)
	if err != nil || len(rows) != 0 {
		t.Fatal(rows, err)
	}
	if err = service.Content.Publish(ctx, content.PublishCommand{ActorID: user, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: 1}); !errors.Is(err, content.ErrForbidden) {
		t.Fatal("private article published by unrelated member", err)
	}
}
