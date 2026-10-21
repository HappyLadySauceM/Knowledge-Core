package svc

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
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
	query := organization.OrganizationQuery{UserID: owner.UserID, OrganizationID: owner.OrganizationID}
	require(service.Organization.CreateDepartment(ctx, organization.DepartmentCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Name: "Editorial"}))
	departments, err := service.Organization.Departments(ctx, query)
	require(err)
	if len(departments) != 1 {
		t.Fatal(departments)
	}
	members, _, err := service.Organization.Members(ctx, organization.MembersQuery{UserID: owner.UserID, OrganizationID: owner.OrganizationID, Limit: 20})
	require(err)
	if len(members) != 1 {
		t.Fatal(members)
	}
	require(service.Organization.SetMemberDepartments(ctx, organization.AssignDepartmentsCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, MembershipID: members[0].ID, DepartmentIDs: []string{departments[0].ID}, PrimaryDepartmentID: departments[0].ID}))
	article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, Title: "Acceptance", Slug: "acceptance", Body: "initial", Visibility: "private"})
	require(err)
	proposal, err := service.Content.Propose(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, Title: "Reviewed", Body: "reviewed snapshot", BaseRevision: 1})
	require(err)
	article, err = service.Content.AcceptProposal(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, ID: proposal.ID})
	require(err)
	require(service.Content.Publish(ctx, content.PublishCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, ExpectedRevision: 2}))
	article, err = service.Content.Revise(ctx, content.ArticleCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID, Title: "Private followup", Slug: "acceptance", Body: "private followup", Visibility: "private", ExpectedRevision: 2})
	require(err)
	public, err := service.Content.PublishedBySlug(ctx, "acceptance")
	require(err)
	if public.Body != "reviewed snapshot" || public.Revision != 2 {
		t.Fatal("draft replaced publication", public)
	}
	rejected, err := service.Content.Propose(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, Title: "Rejected", Body: "rejected text", BaseRevision: 3})
	require(err)
	require(service.Content.RejectProposal(ctx, content.ProposalCommand{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ArticleID: article.ID, ID: rejected.ID, Reason: "Needs sources"}))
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
	members, _, err = restored.Organization.Members(ctx, organization.MembersQuery{UserID: owner.UserID, OrganizationID: owner.OrganizationID, Limit: 20})
	require(err)
	if len(members) != 1 || members[0].PrimaryDepartmentID != departments[0].ID || len(members[0].DepartmentIDs) != 1 {
		t.Fatal("assignment not restored", members)
	}
	article, err = restored.Content.Get(ctx, content.ArticleQuery{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID})
	require(err)
	if article.Revision != 3 || article.Body != "private followup" || article.PublishedRevision != 0 {
		t.Fatal("draft/withdrawal not restored", article)
	}
	if _, err = restored.Content.PublishedBySlug(ctx, "acceptance"); !errors.Is(err, content.ErrNotFound) {
		t.Fatal("withdrawn publication became public", err)
	}
	proposals, err := restored.Content.Proposals(ctx, content.ArticleQuery{ActorID: owner.UserID, OrganizationID: owner.OrganizationID, ID: article.ID})
	require(err)
	if len(proposals) != 2 {
		t.Fatal("review history lost", proposals)
	}
	for _, p := range proposals {
		if p.ReviewedBy != owner.UserID || p.ReviewedAt == nil {
			t.Fatal("review identity lost", p)
		}
		if p.ID == rejected.ID && (p.Status != "rejected" || p.RejectionReason != "Needs sources") {
			t.Fatal("rejection lost", p)
		}
		if p.ID == proposal.ID && p.Status != "accepted" {
			t.Fatal("acceptance lost", p)
		}
	}
	var audits int64
	require(restored.DB.Raw("SELECT COUNT(*) FROM audit_events WHERE action IN ('content.proposal.accepted','content.proposal.rejected')").Scan(&audits).Error)
	if audits != 2 {
		t.Fatal("review audit not restored", audits)
	}
	require(restored.CheckReady(ctx))
}
