package assembly_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	contentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/content/infrastructure"
	orgapp "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

// TestContentDeploymentBoundary rejects imported multi-organization data on both backends.
// TestContentDeploymentBoundary 验证双方言均拒绝导入的多组织部署。
func TestContentDeploymentBoundary(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			if err := orgapp.ValidateDeployment(f.ctx, f.orgs); err != nil {
				t.Fatal(err)
			}
			_, actor := organizationOwner(t, f)
			if err := orgapp.ValidateDeployment(f.ctx, f.orgs); err != nil {
				t.Fatal(err)
			}
			orgID, memberID := schemaID(t), schemaID(t)
			org, err := orgdomain.NewOrganization(orgdomain.OrganizationID(orgID), "Imported", orgdomain.MembershipID(memberID), actor)
			if err != nil {
				t.Fatal(err)
			}
			member, err := orgdomain.NewMembership(orgdomain.MembershipID(memberID), orgdomain.OrganizationID(orgID), actor, orgdomain.RoleAdmin)
			if err != nil {
				t.Fatal(err)
			}
			if err := assembly.NewOrganizationWork(f.db, nil).Within(f.ctx, func(tx orgapp.Transaction) error {
				if err := tx.Organizations.InsertOrganization(f.ctx, org); err != nil {
					return err
				}
				return tx.Memberships.InsertMembership(f.ctx, member)
			}); err != nil {
				t.Fatal(err)
			}
			if err := orgapp.ValidateDeployment(f.ctx, f.orgs); err == nil {
				t.Fatal("multiple organizations accepted")
			}
			ctx, cancel := context.WithCancel(f.ctx)
			cancel()
			if err := orgapp.ValidateDeployment(ctx, f.orgs); !errors.Is(err, context.Canceled) {
				t.Fatal("cancellation lost", err)
			}
			if count, err := f.orgs.OrganizationCount(f.ctx); err != nil || count != 2 {
				t.Fatal("validation modified organizations", count, err)
			}
		})
	}
}

type failedContentAudit struct{}

func (failedContentAudit) Record(context.Context, content.AuditRecord) error {
	return errors.New("injected audit failure")
}

type failedContentWork struct{ content.UnitOfWork }

func (w failedContentWork) Within(ctx context.Context, fn func(content.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx content.Transaction) error { tx.Audit = failedContentAudit{}; return fn(tx) })
}
func TestContentRollbackPermissionsAndVersionProtection(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			member := f.account(t, "editor@example.com")
			m, err := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), string(member.Snapshot().ID), orgdomain.RoleMember)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.orgs.InsertMembership(f.ctx, m); err != nil {
				t.Fatal(err)
			}
			actor := string(member.Snapshot().ID)
			store := contentinfra.NewStore(f.db)
			service := content.New(assembly.NewContentWork(f.db, nil), store)
			broken := content.New(failedContentWork{assembly.NewContentWork(f.db, nil)}, store)
			article, err := service.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "First", Slug: "first", Body: "public snapshot", Visibility: "organization"})
			if err != nil {
				t.Fatal(err)
			}
			if err := service.Publish(f.ctx, content.PublishCommand{ActorID: actor, OrganizationID: org, ID: article.ID, ExpectedRevision: 1}); !errors.Is(err, content.ErrForbidden) {
				t.Fatal("member published someone else's article", err)
			}
			if err := service.Publish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedRevision: 1}); err != nil {
				t.Fatal(err)
			}
			query := content.ArticleQuery{ActorID: actor, OrganizationID: org, ID: article.ID}
			publishedDraft, err := service.Get(f.ctx, query)
			if err != nil || publishedDraft.Version < 2 {
				t.Fatal(err)
			}
			edit := content.ArticleCommand{ActorID: owner, OrganizationID: org, ID: article.ID, Title: "First", Slug: "first", Body: "draft", Visibility: "organization", ExpectedRevision: 1}
			if _, err = broken.Revise(f.ctx, edit); err == nil {
				t.Fatal("failed audit committed changes")
			}
			after, err := service.Revise(f.ctx, edit)
			if err != nil {
				t.Fatal(err)
			}
			history, err := service.Revisions(f.ctx, query)
			if err != nil || len(history) != 2 || history[0].EditorID != owner || history[1].EditorID != owner {
				t.Fatal("revision attribution missing", history, err)
			}
			post, err := service.PublishedBySlug(f.ctx, "first")
			if err != nil || post.Body != "public snapshot" || post.Revision != 1 {
				t.Fatal("acceptance changed publication", err)
			}
			for _, action := range []func(context.Context, content.PublishCommand) error{service.Unpublish, service.Delete} {
				if err := action(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedVersion: publishedDraft.Version}); !errors.Is(err, content.ErrConflict) {
					t.Fatal("stale destructive operation succeeded", err)
				}
			}
			if err := service.SaveSite(f.ctx, actor, org, content.Site{Title: "Not owner"}); !errors.Is(err, content.ErrForbidden) {
				t.Fatal("member changed site", err)
			}
			if err := service.SaveSite(f.ctx, owner, org, content.Site{Title: "Site", Version: 1}); err != nil {
				t.Fatal(err)
			}
			if err := service.Unpublish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedVersion: after.Version}); err != nil {
				t.Fatal(err)
			}
			if _, err := service.PublishedBySlug(f.ctx, "first"); !errors.Is(err, content.ErrNotFound) {
				t.Fatal("withdrawal did not hide publication", err)
			}
		})
	}
}

func TestContentHistoryPaginationBeyondOneHundred(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			service := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			command := content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "History", Slug: "history", Visibility: "private"}
			article, err := service.Create(f.ctx, command)
			if err != nil {
				t.Fatal(err)
			}
			command.ID = article.ID
			for i := 1; i <= 102; i++ {
				command.ExpectedRevision = article.Revision
				command.Body = fmt.Sprint(i)
				article, err = service.Revise(f.ctx, command)
				if err != nil {
					t.Fatal(err)
				}
			}
			query := content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: article.ID, Offset: 100, Limit: 10}
			revisions, err := service.Revisions(f.ctx, query)
			if err != nil || len(revisions) != 3 || revisions[2].Revision != 1 {
				t.Fatal("old revision inaccessible", len(revisions), err)
			}
			query.Offset = 1000
			if rows, err := service.Revisions(f.ctx, query); err != nil || len(rows) != 0 {
				t.Fatal(err)
			}
		})
	}
}

// TestBlogPublicationAndModeration checks that discovery and comments follow the public revision.
// TestBlogPublicationAndModeration 验证公开文章的元数据、评论开关和审核结果只跟随发布版本。
func TestBlogPublicationAndModeration(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			f := organizationFixture(t, driver)
			site, actor := organizationOwner(t, f)
			ctx := f.ctx
			s := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			term := content.Term{Kind: "tags", Slug: "notes", Name: "随笔"}
			check(s.SaveTerm(ctx, term, "POST"))
			cmd := content.ArticleCommand{ActorID: actor, OrganizationID: site, Title: "First", Slug: "first", Tags: []string{"notes"}, Body: "body", Featured: 1, Summary: "public", Visibility: "private"}
			a, err := s.Create(ctx, cmd)
			check(err)
			if err = s.SaveTerm(ctx, term, "DELETE"); !errors.Is(err, content.ErrConflict) {
				t.Fatal("deleted referenced term", err)
			}
			if err = s.Submit(ctx, "first", "visitor", "hello"); !errors.Is(err, content.ErrNotFound) {
				t.Fatal("accepted draft comment", err)
			}
			publish := content.PublishCommand{ActorID: actor, OrganizationID: site, ID: a.ID, ExpectedRevision: 1}
			check(s.Publish(ctx, publish))
			first, err := s.PublishedBySlug(ctx, "first")
			check(err)
			if first.PublishedAt == nil || first.Featured != 1 || first.Summary != "public" {
				t.Fatal(first)
			}
			cmd.ID = a.ID
			cmd.ExpectedRevision = 1
			cmd.Summary = "draft"
			cmd.Closed = true
			_, err = s.Revise(ctx, cmd)
			check(err)
			check(s.Submit(ctx, "first", "visitor", "hello"))
			if err = s.Submit(ctx, "first", "visitor", "hello"); !errors.Is(err, content.ErrConflict) {
				t.Fatal("duplicate accepted", err)
			}
			pending, err := s.Comments(ctx, "", 0)
			check(err)
			if len(pending) != 1 || pending[0].Status != "pending" {
				t.Fatal(pending)
			}
			public, err := s.Comments(ctx, "first", 0)
			check(err)
			if len(public) != 0 {
				t.Fatal("pending comment visible", public)
			}
			check(s.Moderate(ctx, pending[0].ID, "approved", "reply"))
			publish.ExpectedRevision = 2
			check(s.Publish(ctx, publish))
			second, err := s.PublishedBySlug(ctx, "first")
			check(err)
			if second.PublishedAt == nil || !second.PublishedAt.Equal(*first.PublishedAt) || !second.Closed {
				t.Fatal(second)
			}
			if err = s.Submit(ctx, "first", "visitor", "again"); !errors.Is(err, content.ErrForbidden) {
				t.Fatal("closed comment accepted", err)
			}
			public, err = s.Comments(ctx, "first", 0)
			check(err)
			if len(public) != 1 || public[0].Reply != "reply" {
				t.Fatal(public)
			}
			check(s.Moderate(ctx, public[0].ID, "rejected", ""))
			public, err = s.Comments(ctx, "first", 0)
			check(err)
			if len(public) != 0 {
				t.Fatal(public)
			}
			check(s.Moderate(ctx, pending[0].ID, "delete", ""))
		})
	}
}
