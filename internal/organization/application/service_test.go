package application

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/contracts"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

const testOrg = "00000000-0000-4000-8000-000000000001"
const testOwner = "00000000-0000-4000-8000-000000000002"
const testUser = "00000000-0000-4000-8000-000000000003"

type organizationStub struct {
	OrganizationRepository
	MembershipRepository
	DepartmentRepository
	InvitationRepository
	QueryRepository
	organization domain.Organization
	owner        domain.Membership
	invitation   domain.Invitation
	mail         notification.PreparedEmail
	events       []AuditRecord
	directoryErr error
	batchCalls   int
	emptyMembers bool
}

func (r *organizationStub) Within(_ context.Context, fn func(Transaction) error) error {
	return fn(Transaction{Organizations: r, Memberships: r, Departments: r, Invitations: r, Queries: r, Emails: r, Audit: r})
}
func (r *organizationStub) Read(ctx context.Context, fn func(Transaction) error) error {
	return r.Within(ctx, fn)
}
func (r *organizationStub) LoadOrganization(context.Context, string, LockMode) (domain.Organization, error) {
	return r.organization, nil
}
func (r *organizationStub) LoadMembers(context.Context, string, string, string, LockMode) ([]domain.Membership, error) {
	return []domain.Membership{r.owner}, nil
}
func (r *organizationStub) InsertInvitation(_ context.Context, v domain.Invitation) error {
	r.invitation = v
	return nil
}
func (r *organizationStub) Enqueue(_ context.Context, v notification.PreparedEmail) error {
	r.mail = v
	return nil
}
func (r *organizationStub) Record(_ context.Context, v AuditRecord) error {
	r.events = append(r.events, v)
	return nil
}
func (r *organizationStub) AccountProfile(context.Context, string) (identity.AccountProfile, error) {
	return identity.AccountProfile{ID: testUser, Email: "invitee@example.com", Active: true, EmailVerified: true}, nil
}
func (r *organizationStub) AccountProfiles(context.Context, []string) (map[string]identity.AccountProfile, error) {
	r.batchCalls++
	return nil, r.directoryErr
}
func (r *organizationStub) Members(context.Context, string, int, int) ([]Member, int64, error) {
	if r.emptyMembers {
		return nil, 0, nil
	}
	return []Member{{ID: testOwner, UserID: testUser}}, 1, nil
}

type capturingEmailPreparer struct{ command notification.EmailCommand }

func (p *capturingEmailPreparer) Prepare(_ context.Context, c notification.EmailCommand) (notification.PreparedEmail, error) {
	p.command = c
	return notification.PreparedEmail{ID: "mail-id", Recipient: c.Recipient, Subject: "fixed", Ciphertext: "encrypted", AvailableAt: c.AvailableAt, ExpiresAt: c.ExpiresAt}, nil
}
func organizationTestService(t *testing.T) (*Service, *organizationStub, *capturingEmailPreparer) {
	t.Helper()
	o, e := domain.RestoreOrganization(domain.OrganizationState{ID: testOrg, OwnerMembershipID: testOwner, Name: "Example", Version: 1})
	if e != nil {
		t.Fatal(e)
	}
	m, e := domain.NewMembership(testOwner, testOrg, testUser, domain.RoleAdmin)
	if e != nil {
		t.Fatal(e)
	}
	r := &organizationStub{organization: o, owner: m}
	p := &capturingEmailPreparer{}
	s, e := New(Dependencies{Work: r, Queries: r, Invitations: r, Directory: r, EmailPreparer: p}, "https://app.example.com")
	if e != nil {
		t.Fatal(e)
	}
	return s, r, p
}
func TestOwnershipTransferRequiresRecentAuthentication(t *testing.T) {
	s, _, _ := organizationTestService(t)
	if e := s.Transfer(context.Background(), TransferCommand{ActorID: testUser, OrganizationID: testOrg, MembershipID: testOwner, AuthTime: time.Now().Add(-11 * time.Minute).Unix()}); !errors.Is(e, domain.ErrReauthenticationRequired) {
		t.Fatal(e)
	}
}
func TestInvitePreparesOrganizationNotification(t *testing.T) {
	s, r, p := organizationTestService(t)
	if e := s.Invite(context.Background(), InviteCommand{ActorID: testUser, OrganizationID: testOrg, Email: "Invitee@example.com", Role: domain.RoleMember}); e != nil {
		t.Fatal(e)
	}
	v := r.invitation.Snapshot()
	if p.command.Template != notification.TemplateOrganizationInvite || p.command.Recipient != "invitee@example.com" {
		t.Fatal("wrong notification contract")
	}
	link := p.command.Variables["action_url"]
	parsed, e := url.Parse(link)
	if e != nil || !strings.HasPrefix(link, "https://app.example.com/accept-invitation?token=") || hash(parsed.Query().Get("token")) != v.TokenHash {
		t.Fatal("token handoff mismatch")
	}
	if r.mail.Ciphertext != "encrypted" || r.mail.Recipient != v.Email || len(r.events) != 1 {
		t.Fatal("queue or audit missing")
	}
}
func TestMemberDirectoryFailureReturnsNoPartialPage(t *testing.T) {
	s, r, _ := organizationTestService(t)
	r.directoryErr = errors.New("directory unavailable")
	items, total, e := s.Members(context.Background(), MembersQuery{UserID: testUser, OrganizationID: testOrg, Offset: 0, Limit: 50})
	if !errors.Is(e, domain.ErrUnavailable) || items != nil || total != 0 || r.batchCalls != 1 {
		t.Fatalf("partial or unbatched response: %v %d %v", items, total, e)
	}
}

// acceptanceStore makes eligibility rechecks and invitation/member writes observable.
// acceptanceStore 使资格复核及邀请和成员写入可被测试观察。
type acceptanceStore struct {
	*organizationStub
	profile     identity.AccountProfile
	eligibility identity.AccountProfile
	member      domain.Membership
	writes      int
	checks      int
	failure     error
}

func (r *acceptanceStore) AccountProfile(context.Context, string) (identity.AccountProfile, error) {
	return r.profile, nil
}
func (r *acceptanceStore) EligibleAccount(context.Context, string) (identity.AccountProfile, error) {
	r.checks++
	return r.eligibility, nil
}
func (r *acceptanceStore) Within(_ context.Context, fn func(Transaction) error) error {
	return fn(Transaction{Eligibility: r, Organizations: r, Memberships: r, Invitations: r, Audit: r})
}
func (r *acceptanceStore) InvitationByDigest(_ context.Context, digest string, _ LockMode) (domain.Invitation, error) {
	if r.invitation.Snapshot().TokenHash != digest {
		return domain.Invitation{}, domain.ErrNotFound
	}
	return r.invitation, nil
}
func (r *acceptanceStore) MemberByUser(context.Context, string, string, LockMode) (domain.Membership, error) {
	if r.member.Snapshot().ID == "" {
		return domain.Membership{}, domain.ErrNotFound
	}
	return r.member, nil
}
func (r *acceptanceStore) InsertMembership(_ context.Context, v domain.Membership) error {
	if r.failure != nil {
		return r.failure
	}
	r.writes++
	r.member = v
	return nil
}
func (r *acceptanceStore) SaveMembership(ctx context.Context, v domain.Membership) error {
	return r.InsertMembership(ctx, v)
}
func (r *acceptanceStore) SaveInvitation(_ context.Context, v domain.Invitation) error {
	r.invitation = v
	return nil
}
func TestInvitationAcceptancePaths(t *testing.T) {
	for _, name := range []string{"new", "removed", "active", "suspended", "email mismatch", "disabled", "unverified", "eligibility changed", "expired", "revoked", "consumed", "member failure"} {
		t.Run(name, func(t *testing.T) {
			s, base, _ := organizationTestService(t)
			ctx := context.Background()
			if err := s.Invite(ctx, InviteCommand{ActorID: testUser, OrganizationID: testOrg, Email: "invitee@example.com", Role: "member"}); err != nil {
				t.Fatal(err)
			}
			raw := base.invitation.Snapshot()
			raw.TokenHash = hash("invitation-token")
			profile := identity.AccountProfile{ID: "00000000-0000-4000-8000-000000000004", Email: "invitee@example.com", Active: true, EmailVerified: true}
			r := &acceptanceStore{organizationStub: base, profile: profile, eligibility: profile}
			want := error(nil)
			switch name {
			case "removed", "active", "suspended":
				status := domain.Removed
				if name == "active" {
					status = domain.Active
				}
				if name == "suspended" {
					status = domain.Suspended
				}
				m, err := domain.RestoreMembership(domain.MembershipState{ID: "00000000-0000-4000-8000-000000000005", OrganizationID: testOrg, UserID: profile.ID, Role: domain.RoleMember, Status: status, Version: 1})
				if err != nil {
					t.Fatal(err)
				}
				r.member = m
				if name != "removed" {
					want = domain.ErrConflict
				}
			case "email mismatch":
				r.profile.Email = "other@example.com"
				r.eligibility = r.profile
				want = domain.ErrConflict
			case "disabled":
				r.profile.Active = false
				want = domain.ErrForbidden
			case "unverified":
				r.profile.EmailVerified = false
				want = domain.ErrForbidden
			case "eligibility changed":
				r.eligibility.Active = false
				want = domain.ErrForbidden
			case "expired":
				raw.ExpiresAt = time.Now().Add(-time.Second).Unix()
				want = domain.ErrConflict
			case "revoked":
				at := time.Now().Unix()
				raw.RevokedAt = &at
				want = domain.ErrConflict
			case "consumed":
				at := time.Now().Unix()
				raw.AcceptedAt = &at
				want = domain.ErrConflict
			case "member failure":
				r.failure = context.DeadlineExceeded
				want = r.failure
			}
			invitation, err := domain.RestoreInvitation(raw)
			if err != nil {
				t.Fatal(err)
			}
			r.invitation = invitation
			s.deps.Work = r
			s.deps.Directory = r
			s.deps.Invitations = r
			before := len(r.events)
			err = s.Accept(ctx, AcceptCommand{UserID: profile.ID, Token: "invitation-token"})
			if !errors.Is(err, want) {
				t.Fatalf("Accept: %v want %v", err, want)
			}
			if want == nil {
				if r.writes != 1 || r.checks != 1 || r.member.Snapshot().Status != domain.Active || r.invitation.Snapshot().AcceptedAt == nil || len(r.events) != before+1 {
					t.Fatal("acceptance omitted member, consumption, eligibility or audit")
				}
				if err := s.Accept(ctx, AcceptCommand{UserID: profile.ID, Token: "invitation-token"}); err == nil {
					t.Fatal("accepted invitation replayed")
				}
			} else if !reflect.DeepEqual(r.invitation.Snapshot().AcceptedAt, raw.AcceptedAt) || len(r.events) != before {
				t.Fatal("failed acceptance saved consumption or audit")
			}
		})
	}
}
func TestInvitationPermissionDenied(t *testing.T) {
	s, r, _ := organizationTestService(t)
	state := r.owner.Snapshot()
	state.ID = "00000000-0000-4000-8000-000000000010"
	state.Role = domain.RoleMember
	m, err := domain.RestoreMembership(state)
	if err != nil {
		t.Fatal(err)
	}
	r.owner = m
	if err := s.Invite(context.Background(), InviteCommand{ActorID: testUser, OrganizationID: testOrg, Email: "invitee@example.com", Role: "member"}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatal("ordinary member invited", err)
	}
	if r.invitation.Snapshot().ID != "" || r.mail.ID != "" {
		t.Fatal("denied invitation persisted")
	}
}

func (r *organizationStub) Organizations(context.Context, string) ([]Organization, error) {
	return nil, nil
}
func (r *organizationStub) Departments(context.Context, string) ([]Department, error) {
	return nil, nil
}
func (r *organizationStub) Invitations(context.Context, string) ([]Invitation, error) {
	return nil, nil
}
func TestEmptyOrganizationQueriesReturnCollections(t *testing.T) {
	s, r, _ := organizationTestService(t)
	ctx := context.Background()
	query := OrganizationQuery{UserID: testUser, OrganizationID: testOrg}
	orgs, err := s.List(ctx, testUser)
	if err != nil || orgs == nil || len(orgs) != 0 {
		t.Fatal("empty organizations", err)
	}
	departments, err := s.Departments(ctx, query)
	if err != nil || departments == nil || len(departments) != 0 {
		t.Fatal("empty departments", err)
	}
	invitations, err := s.Invitations(ctx, query)
	if err != nil || invitations == nil || len(invitations) != 0 {
		t.Fatal("empty invitations", err)
	}
	r.emptyMembers = true
	members, total, err := s.Members(ctx, MembersQuery{UserID: testUser, OrganizationID: testOrg})
	if err != nil || members == nil || len(members) != 0 || total != 0 {
		t.Fatal("empty members", err)
	}
}
