package assembly_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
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
func TestContentReviewRollbackPermissionsAndVersionProtection(t *testing.T) {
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
			p, err := service.Propose(f.ctx, content.ProposalCommand{ActorID: actor, OrganizationID: org, ArticleID: article.ID, Title: "Proposal", Body: "candidate", BaseRevision: 1})
			if err != nil {
				t.Fatal(err)
			}
			review := content.ProposalCommand{ActorID: actor, OrganizationID: org, ArticleID: article.ID, ID: p.ID, Reason: "needs evidence"}
			if result, err := broken.AcceptProposal(f.ctx, review); err == nil || result.ID != "" {
				t.Fatal("failed review returned draft", err)
			}
			if err := broken.RejectProposal(f.ctx, review); err == nil {
				t.Fatal("failed audit committed rejection")
			}
			proposals, err := service.Proposals(f.ctx, query)
			if err != nil || len(proposals) != 1 || proposals[0].Status != "pending" || proposals[0].ReviewedAt != nil {
				t.Fatal("review failure partially committed", err)
			}
			after, err := service.Get(f.ctx, query)
			if err != nil || after.Version != publishedDraft.Version || after.Revision != 1 || after.Body != "public snapshot" {
				t.Fatal("failed acceptance changed draft", err)
			}
			var auditCount int64
			if err := f.db.Table("audit_events").Where("action LIKE 'content.proposal.%'").Count(&auditCount).Error; err != nil || auditCount != 0 {
				t.Fatal("failed audit retained review", auditCount, err)
			}
			if err := service.RejectProposal(f.ctx, review); err != nil {
				t.Fatal(err)
			}
			proposals, err = service.Proposals(f.ctx, query)
			if err != nil || proposals[0].Status != "rejected" || proposals[0].ReviewedBy != actor || proposals[0].ReviewedAt == nil || proposals[0].RejectionReason != review.Reason {
				t.Fatal("rejection metadata missing", err)
			}
			if _, err := service.AcceptProposal(f.ctx, review); !errors.Is(err, content.ErrConflict) {
				t.Fatal("rejection accepted later", err)
			}
			if err := service.RejectProposal(f.ctx, review); !errors.Is(err, content.ErrConflict) {
				t.Fatal("repeated rejection accepted", err)
			}
			category, tags := "Approved", []string{"reviewed"}
			p, err = service.Propose(f.ctx, content.ProposalCommand{ActorID: owner, OrganizationID: org, ArticleID: article.ID, Title: "Accepted", Body: "new draft", BaseRevision: 1, Category: &category, Tags: &tags})
			if err != nil {
				t.Fatal(err)
			}
			review.ID = p.ID
			after, err = service.AcceptProposal(f.ctx, review)
			if err != nil || after.Revision != 2 || after.Category != "Approved" || len(after.Tags) != 1 || after.Tags[0] != "reviewed" || after.EditorID != owner {
				t.Fatal("accepted metadata or proposing author missing", after, err)
			}
			history, err := service.Revisions(f.ctx, query)
			if err != nil || len(history) != 2 || history[0].EditorID != owner || history[1].EditorID != owner {
				t.Fatal("revision attribution missing", history, err)
			}
			post, err := service.PublishedBySlug(f.ctx, "first")
			if err != nil || post.Body != "public snapshot" || post.Revision != 1 {
				t.Fatal("acceptance changed publication", err)
			}
			if err := service.RejectProposal(f.ctx, review); !errors.Is(err, content.ErrConflict) {
				t.Fatal("accepted proposal rejected later", err)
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
			if err := f.db.Table("audit_events").Where("action LIKE 'content.proposal.%'").Count(&auditCount).Error; err != nil || auditCount != 2 {
				t.Fatal("review audits missing", auditCount, err)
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
				if _, err := service.Propose(f.ctx, content.ProposalCommand{ActorID: owner, OrganizationID: org, ArticleID: article.ID, Title: "Candidate", BaseRevision: article.Revision}); err != nil {
					t.Fatal(err)
				}
			}
			query := content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: article.ID, Offset: 100, Limit: 10}
			revisions, err := service.Revisions(f.ctx, query)
			if err != nil || len(revisions) != 3 || revisions[2].Revision != 1 {
				t.Fatal("old revision inaccessible", len(revisions), err)
			}
			proposals, err := service.Proposals(f.ctx, query)
			if err != nil || len(proposals) != 2 {
				t.Fatal("old proposal inaccessible", len(proposals), err)
			}
			query.Offset = 1000
			if rows, err := service.Revisions(f.ctx, query); err != nil || len(rows) != 0 {
				t.Fatal(err)
			}
		})
	}
}

func TestContentAcceptAndRejectHaveOneWinner(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			service := content.New(assembly.NewContentWork(f.db, nil), contentinfra.NewStore(f.db))
			peer := service
			if backend == "sqlite" {
				var path string
				if err := f.db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path).Error; err != nil {
					t.Fatal(err)
				}
				db := openOrganizationSQLite(t, path)
				peer = content.New(assembly.NewContentWork(db, nil), contentinfra.NewStore(db))
			}
			article, err := service.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Race", Slug: "race", Visibility: "organization"})
			if err != nil {
				t.Fatal(err)
			}
			p, err := service.Propose(f.ctx, content.ProposalCommand{ActorID: owner, OrganizationID: org, ArticleID: article.ID, Title: "Candidate", Body: "candidate", BaseRevision: 1})
			if err != nil {
				t.Fatal(err)
			}
			command := content.ProposalCommand{ActorID: owner, OrganizationID: org, ArticleID: article.ID, ID: p.ID, Reason: "reason"}
			start := make(chan struct{})
			results := make(chan error, 2)
			var group sync.WaitGroup
			group.Go(func() { <-start; _, err := service.AcceptProposal(f.ctx, command); results <- err })
			group.Go(func() { <-start; results <- peer.RejectProposal(f.ctx, command) })
			close(start)
			group.Wait()
			close(results)
			winners := 0
			for err := range results {
				if err == nil {
					winners++
				} else if !errors.Is(err, content.ErrConflict) {
					t.Fatal(err)
				}
			}
			if winners != 1 {
				t.Fatal("review winners", winners)
			}
			query := content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: article.ID}
			rows, err := service.Proposals(f.ctx, query)
			if err != nil || len(rows) != 1 || rows[0].Status == "pending" || rows[0].ReviewedAt == nil {
				t.Fatal("decision metadata missing", err)
			}
			current, err := service.Get(f.ctx, query)
			if err != nil {
				t.Fatal(err)
			}
			if (rows[0].Status == "accepted" && current.Revision != 2) || (rows[0].Status == "rejected" && current.Revision != 1) {
				t.Fatal("article disagrees with review")
			}
			var count int64
			if err := f.db.Table("audit_events").Where("target_id=? AND action LIKE 'content.proposal.%'", p.ID).Count(&count).Error; err != nil || count != 1 {
				t.Fatal("review audit count", count, err)
			}
		})
	}
}
