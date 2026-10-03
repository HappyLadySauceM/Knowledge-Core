package application

import (
	"context"
	"errors"
	"net/url"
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
