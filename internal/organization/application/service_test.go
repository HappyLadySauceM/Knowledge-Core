package application

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type transferRepositoryStub struct{ Repository }

type emailPreparerStub struct{}

func (emailPreparerStub) Prepare(_ context.Context, command notification.EmailCommand) (notification.PreparedEmail, error) {
	return notification.PreparedEmail{ID: "mail-id", Recipient: command.Recipient, Subject: "subject", Ciphertext: "ciphertext", AvailableAt: command.AvailableAt, ExpiresAt: command.ExpiresAt}, nil
}

type invitationRepositoryStub struct {
	Repository
	invitation Invitation
	mail       notification.PreparedEmail
}

func (s *invitationRepositoryStub) Role(context.Context, string, string) (string, error) {
	return domain.RoleOwner, nil
}
func (s *invitationRepositoryStub) Invite(_ context.Context, _ string, invitation Invitation, mail notification.PreparedEmail) error {
	s.invitation, s.mail = invitation, mail
	return nil
}

type capturingEmailPreparer struct{ command notification.EmailCommand }

func (s *capturingEmailPreparer) Prepare(_ context.Context, command notification.EmailCommand) (notification.PreparedEmail, error) {
	s.command = command
	return notification.PreparedEmail{ID: "mail-id", Recipient: command.Recipient, Subject: "fixed", Ciphertext: "encrypted", AvailableAt: command.AvailableAt, ExpiresAt: command.ExpiresAt}, nil
}

// TestOwnershipTransferRequiresRecentAuthentication keeps the sensitive-use-case rule in the application layer.
// TestOwnershipTransferRequiresRecentAuthentication 确保近期认证规则由组织应用层执行。
func TestOwnershipTransferRequiresRecentAuthentication(t *testing.T) {
	service, err := New(transferRepositoryStub{}, emailPreparerStub{}, "https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	err = service.Transfer(context.Background(), "user-id", "organization-id", "membership-id", time.Now().Add(-11*time.Minute).Unix())
	if err != domain.ErrReauthenticationRequired {
		t.Fatalf("transfer error = %v, want recent authentication requirement", err)
	}
}

func TestInvitePreparesOrganizationNotification(t *testing.T) {
	repository := &invitationRepositoryStub{}
	preparer := &capturingEmailPreparer{}
	service, err := New(repository, preparer, "https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Invite(context.Background(), "owner-id", "org-id", "Invitee@example.com", domain.RoleMember); err != nil {
		t.Fatalf("invite organization member: %v", err)
	}
	if preparer.command.Template != notification.TemplateOrganizationInvite || preparer.command.Recipient != "invitee@example.com" {
		t.Fatalf("notification command = %+v", preparer.command)
	}
	link := preparer.command.Variables["action_url"]
	if !strings.HasPrefix(link, "https://app.example.com/accept-invitation?token=") {
		t.Fatalf("invitation URL = %q", link)
	}
	parsed, err := url.Parse(link)
	if err != nil || parsed.Query().Get("token") == "" || hash(parsed.Query().Get("token")) != repository.invitation.TokenHash {
		t.Fatal("notification link token does not match the persisted invitation digest")
	}
	if repository.mail.Ciphertext != "encrypted" || repository.mail.Recipient != repository.invitation.Email {
		t.Fatal("invitation and prepared notification were not passed together to the repository")
	}
}
