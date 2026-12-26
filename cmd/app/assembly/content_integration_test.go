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
	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"gorm.io/gorm"
)

// TestOwnedSiteRequiresActiveOwner distinguishes the owner from other historical admins.
// TestOwnedSiteRequiresActiveOwner 验证只有活跃的站主可访问后台，旧管理员没有站主权限。
func TestOwnedSiteRequiresActiveOwner(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			site, owner := organizationOwner(t, f)
			admin := string(f.account(t, "admin@example.com").Snapshot().ID)
			member, err := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(site), admin, orgdomain.RoleAdmin)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.orgs.InsertMembership(f.ctx, member); err != nil {
				t.Fatal(err)
			}
			owners := orgapp.New(f.orgs)
			if id, err := owners.OwnedSiteID(f.ctx, owner); err != nil || id != site {
				t.Fatal("active owner lost site access", id, err)
			}
			if id, err := owners.OwnedSiteID(f.ctx, admin); err != nil || id != "" {
				t.Fatal("admin treated as owner", id, err)
			}
			if err := f.db.WithContext(f.ctx).Table("memberships").Where("user_id = ?", owner).Update("status", "suspended").Error; err != nil {
				t.Fatal(err)
			}
			if id, err := owners.OwnedSiteID(f.ctx, owner); err != nil || id != "" {
				t.Fatal("suspended owner retained site access", id, err)
			}
		})
	}
}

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
			if err := f.db.WithContext(f.ctx).Transaction(func(tx *gorm.DB) error {
				store := orginfra.NewStore(tx)
				if err := store.InsertOrganization(f.ctx, org); err != nil {
					return err
				}
				return store.InsertMembership(f.ctx, member)
			}); err != nil {
				t.Fatal(err)
			}
			if id, err := orgapp.New(f.orgs).OwnedSiteID(f.ctx, actor); err != nil || id != "" {
				t.Fatal("ambiguous owner resolved to a site", id, err)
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
			service := content.New(assembly.NewContentWork(f.db), store)
			broken := content.New(failedContentWork{assembly.NewContentWork(f.db)}, store)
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
			settings := content.Site{SocialLinks: []content.SocialLink{{Platform: "rss", Label: "订阅", URL: "/rss.xml", Enabled: true}}, Title: "Site", Version: 1, FoundedOn: "2020-01-02", IcpNumber: "备案", PoliceNumber: "公安备案", Copyright: "版权", Navigation: []content.FooterLink{{Label: "首页", URL: "/"}}, FooterLinks: []content.FooterLink{{Group: "导航", Label: "归档", URL: "/archives", Preview: true}}}
			if err := service.SaveSite(f.ctx, owner, org, settings); err != nil {
				t.Fatal(err)
			}
			stored, err := service.Site(f.ctx)
			if err != nil || len(stored.SocialLinks) != 1 || stored.SocialLinks[0] != settings.SocialLinks[0] || stored.FoundedOn != settings.FoundedOn || len(stored.Navigation) != 1 || stored.IcpNumber != settings.IcpNumber || len(stored.FooterLinks) != 1 || stored.FooterLinks[0] != settings.FooterLinks[0] {
				t.Fatalf("site pages: %+v %v", stored, err)
			}
			if err := service.SaveSite(f.ctx, owner, org, settings); !errors.Is(err, content.ErrConflict) {
				t.Fatal("stale settings accepted", err)
			}
			stored.FooterLinks = nil
			stored.SocialLinks = []content.SocialLink{}
			stored.Navigation = []content.FooterLink{}
			if err := service.SaveSite(f.ctx, owner, org, stored); err != nil {
				t.Fatal(err)
			}
			cleared, err := service.Site(f.ctx)
			if err != nil || cleared.SocialLinks == nil || len(cleared.SocialLinks) != 0 || len(cleared.FooterLinks) != 0 || cleared.Navigation == nil || len(cleared.Navigation) != 0 {
				t.Fatal("site pages not cleared", err)
			}
			if err := service.Unpublish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: article.ID, ExpectedVersion: after.Version}); err != nil {
				t.Fatal(err)
			}
			if _, err := service.PublishedBySlug(f.ctx, "first"); !errors.Is(err, content.ErrNotFound) {
				t.Fatal("withdrawal did not hide publication", err)
			}
			if err := f.db.WithContext(f.ctx).Table("memberships").Where("id = ?", m.Snapshot().ID).Update("status", "suspended").Error; err != nil {
				t.Fatal(err)
			}
			if _, err := service.Get(f.ctx, query); !errors.Is(err, orgapp.ErrForbidden) {
				t.Fatal("suspended membership was not rejected", err)
			}
		})
	}
}

func TestContentHistoryPaginationBeyondOneHundred(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			service := content.New(assembly.NewContentWork(f.db), contentinfra.NewStore(f.db))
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
			s := content.New(assembly.NewContentWork(f.db), contentinfra.NewStore(f.db))
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			term := content.Term{Kind: "tags", Slug: "notes", Name: "随笔"}
			check(s.SaveTerm(ctx, term, content.CreateTerm))
			cmd := content.ArticleCommand{ActorID: actor, OrganizationID: site, Title: "First", Slug: "first", Tags: []string{"notes"}, Body: "body", Featured: 1, Summary: "public", Visibility: "private"}
			a, err := s.Create(ctx, cmd)
			check(err)
			if err = s.SaveTerm(ctx, term, content.DeleteTerm); !errors.Is(err, content.ErrConflict) {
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

func TestFriendModeration(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			f := organizationFixture(t, driver)
			ctx := f.ctx
			s := content.New(assembly.NewContentWork(f.db), contentinfra.NewStore(f.db))
			input := content.FriendInput{Name: "山间", URL: "https://EXAMPLE.org/"}
			row, err := s.AddFriend(ctx, input, "推荐", 10, true)
			if err != nil || row.Status != "pending" || row.Priority != 0 || row.Category != "" {
				t.Fatal(row, err)
			}
			input.URL = "https://example.org"
			if _, err = s.AddFriend(ctx, input, "", 0, true); !errors.Is(err, content.ErrConflict) {
				t.Fatal(err)
			}
			check := func(n int) {
				t.Helper()
				rows, err := s.FriendLinks(ctx, "approved")
				if err != nil || len(rows) != n {
					t.Fatal(rows, err)
				}
			}
			check(0)
			status := "approved"
			if _, err = s.EditFriend(ctx, row.ID, content.FriendPatch{Version: 1, Status: &status}); err != nil {
				t.Fatal(err)
			}
			check(1)
			status = "paused"
			if _, err = s.EditFriend(ctx, row.ID, content.FriendPatch{Version: 2, Status: &status}); err != nil {
				t.Fatal(err)
			}
			check(0)
			if err = s.DeleteFriend(ctx, row.ID, 2); !errors.Is(err, content.ErrConflict) {
				t.Fatal(err)
			}
			if err = s.DeleteFriend(ctx, row.ID, 3); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPagePublication(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			f := organizationFixture(t, driver)
			org, actor := organizationOwner(t, f)
			s := content.New(assembly.NewContentWork(f.db), contentinfra.NewStore(f.db))
			o := content.PageOwner{Org: org, Actor: actor}
			input := content.PageInput{Title: "关于", Slug: "profile", Layout: "site", Format: "html", Source: "<h2>Hello</h2>"}
			c := content.PageChange{}
			change := func(action string) {
				t.Helper()
				v, e := s.ChangePage(f.ctx, o, action, c, input)
				if e != nil {
					t.Fatal(action, e)
				}
				c = content.PageChange{ID: v.ID, Version: v.Version, Revision: v.Revision}
			}
			change("create")
			if _, e := s.PublicPages(f.ctx, "profile"); !errors.Is(e, content.ErrNotFound) {
				t.Fatal(e)
			}
			change("publish")
			site := content.Site{Version: 1, Title: "首页", FooterLinks: []content.FooterLink{{Label: "朋友", PageID: c.ID}}}
			if e := s.SaveSite(f.ctx, actor, org, site); e != nil {
				t.Fatal(e)
			}
			old := c
			input.Source = "secret"
			input.Slug = "intro"
			change("update")
			if _, e := s.ChangePage(f.ctx, o, "publish", old, input); !errors.Is(e, content.ErrConflict) {
				t.Fatal(e)
			}
			v, e := s.PublicPages(f.ctx, "profile")
			if e != nil || v[0].Source != "<h2>Hello</h2>" {
				t.Fatal(v, e)
			}
			change("publish")
			if _, e = s.PublicPages(f.ctx, "profile"); !errors.Is(e, content.ErrNotFound) {
				t.Fatal(e)
			}
			c.Revision = 1
			change("restore")
			if v, e := s.Page(f.ctx, o, c.ID, 0); e != nil || v.Revision != 3 || v.Slug != "profile" {
				t.Fatal(v, e)
			}
			change("unpublish")
			if _, e = s.ChangePage(f.ctx, o, "delete", c, input); !errors.Is(e, content.ErrConflict) {
				t.Fatal(e)
			}
			site.Version = 2
			site.FooterLinks = nil
			if e = s.SaveSite(f.ctx, actor, org, site); e != nil {
				t.Fatal(e)
			}
			change("delete")
			initial, err := s.Page(f.ctx, o, content.LinksPageID, 0)
			if err != nil || initial.Slug != "_links" || initial.Version != 0 {
				t.Fatal(initial, err)
			}
			c = content.PageChange{ID: initial.ID}
			input = initial.PageInput
			input.Title = "自定义朋友"
			change("update")
			change("publish")
			change("reset")
			live, err := s.PublicPages(f.ctx, "_links")
			if err != nil || live[0].Title != input.Title {
				t.Fatal(live, err)
			}
			change("publish")
			live, err = s.PublicPages(f.ctx, "_links")
			if err != nil || live[0].Title != initial.Title {
				t.Fatal(live, err)
			}
			change("unpublish")
			if _, err = s.ChangePage(f.ctx, o, "delete", c, input); !errors.Is(err, content.ErrConflict) {
				t.Fatal(err)
			}
		})
	}
}
