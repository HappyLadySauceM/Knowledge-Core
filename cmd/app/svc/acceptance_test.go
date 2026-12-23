package svc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"

	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
)

// TestSQLiteDeploymentAcceptance joins initialization, collaboration, publication and restoration on the default backends.
// TestSQLiteDeploymentAcceptance 在默认后端串联初始化、协作、发布与恢复验收。
func TestSQLiteDeploymentAcceptance(t *testing.T) {
	ctx := context.Background()
	service := sqliteService(t)
	require := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	owner, err := service.Identity.InitializeOwner(ctx, identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
	require(err)
	auth, err := service.Identity.Login(ctx, identity.LoginCommand{Identifier: "owner@example.com", Password: "Long!LocalOwner97"})
	require(err)
	article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "Acceptance", Slug: "acceptance", Body: "initial", Visibility: "private"})
	require(err)
	article, err = service.Content.Revise(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, Title: "Acceptance", Slug: "acceptance", Body: "reviewed snapshot", Visibility: "private", ExpectedRevision: 1})
	require(err)
	require(service.Content.Publish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: 2}))
	article, err = service.Content.Revise(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, Title: "Private followup", Slug: "acceptance", Body: "private followup", Visibility: "private", ExpectedRevision: 2})
	require(err)
	public, err := service.Content.PublishedBySlug(ctx, "acceptance")
	require(err)
	if public.Body != "reviewed snapshot" || public.Revision != 2 {
		t.Fatal("draft replaced publication", public)
	}
	require(service.Content.Submit(ctx, "acceptance", "Guest", "hello"))
	require(service.Content.Unpublish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedVersion: article.Version}))
	snapshot := filepath.Join(t.TempDir(), "restored.db")
	require(sqlitemigrations.Backup(ctx, service.SQL, snapshot))
	require(service.Close())
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = snapshot
	restored, err := NewServiceContext(ctx, cfg)
	require(err)
	defer restored.Close()
	user, _, err := restored.Identity.Authenticate(ctx, auth.SessionToken)
	require(err)
	if user.ID != owner.UserID {
		t.Fatal("session restored to different user")
	}
	article, err = restored.Content.Get(ctx, content.ArticleQuery{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID})
	require(err)
	if article.Revision != 3 || article.Body != "private followup" || article.PublishedRevision != 0 {
		t.Fatal("draft/withdrawal not restored", article)
	}
	if _, err = restored.Content.PublishedBySlug(ctx, "acceptance"); !errors.Is(err, content.ErrNotFound) {
		t.Fatal("withdrawn publication became public", err)
	}
	comments, err := restored.Content.Comments(ctx, "", 0)
	require(err)
	if len(comments) != 1 || comments[0].Status != "pending" {
		t.Fatal("comment not restored", comments)
	}
	require(restored.CheckReady(ctx))
}
