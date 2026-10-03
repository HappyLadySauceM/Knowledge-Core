package application

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
)

type registrationStoreStub struct {
	Store
	token Token
	mail  notification.PreparedEmail
}

func (s *registrationStoreStub) EmailExists(context.Context, string) (bool, error) { return false, nil }
func (s *registrationStoreStub) CreateTokenAndMail(_ context.Context, token Token, mail notification.PreparedEmail) error {
	s.token, s.mail = token, mail
	return nil
}
func (s *registrationStoreStub) RequestReset(_ context.Context, _ string, token Token, mail notification.PreparedEmail) error {
	s.token, s.mail = token, mail
	return nil
}

type emailPreparerStub struct{ command notification.EmailCommand }

func (s *emailPreparerStub) Prepare(_ context.Context, command notification.EmailCommand) (notification.PreparedEmail, error) {
	s.command = command
	return notification.PreparedEmail{ID: "email-id", Recipient: command.Recipient, Subject: "fixed subject", Ciphertext: "protected-body", AvailableAt: command.AvailableAt, ExpiresAt: command.ExpiresAt}, nil
}

// TestRegistrationPreparesVerificationNotification protects the verification token handoff contract.
// TestRegistrationPreparesVerificationNotification 确保验证令牌通过通知模板数据传递。
func TestRegistrationPreparesVerificationNotification(t *testing.T) {
	store := &registrationStoreStub{}
	preparer := &emailPreparerStub{}
	service, err := New(store, preparer, nil, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Register(context.Background(), "Alice@example.com"); err != nil {
		t.Fatal(err)
	}
	link := preparer.command.Variables["action_url"]
	if !strings.HasPrefix(link, "https://app.example.com/verify-email?token=") {
		t.Fatalf("verification template URL = %q", link)
	}
	token := tokenFromURL(t, link)
	if digest(token) != store.token.Hash {
		t.Fatal("verification template token does not match the stored token digest")
	}
	if store.mail.Ciphertext != "protected-body" || preparer.command.Template != notification.TemplateEmailVerification {
		t.Fatal("verification email was not handed to the selected notification template")
	}
}

// TestPasswordResetPreparesResetNotification protects the password recovery token handoff contract.
// TestPasswordResetPreparesResetNotification 确保重置令牌通过通知模板数据传递。
func TestPasswordResetPreparesResetNotification(t *testing.T) {
	store := &registrationStoreStub{}
	preparer := &emailPreparerStub{}
	service, err := New(store, preparer, nil, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RequestPasswordReset(context.Background(), "Alice@example.com"); err != nil {
		t.Fatal(err)
	}
	link := preparer.command.Variables["action_url"]
	if !strings.HasPrefix(link, "https://app.example.com/reset-password?token=") {
		t.Fatalf("password reset template URL = %q", link)
	}
	if digest(tokenFromURL(t, link)) != store.token.Hash {
		t.Fatal("reset email token does not match the stored token digest")
	}
	if preparer.command.Template != notification.TemplatePasswordReset {
		t.Fatal("password reset email used the wrong notification template")
	}
}

func tokenFromURL(t *testing.T, raw string) string {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err == nil && parsed.Query().Get("token") != "" {
		return parsed.Query().Get("token")
	}
	t.Fatal("URL does not contain a one-time token")
	return ""
}

// TestGitHubLinkRequiresRecentAuthentication protects account linking from stale sessions.
// TestGitHubLinkRequiresRecentAuthentication 确保绑定 GitHub 必须使用近期认证的会话。
func TestGitHubLinkRequiresRecentAuthentication(t *testing.T) {
	service, err := New(&registrationStoreStub{}, &emailPreparerStub{}, githubProviderStub{}, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	for _, authTime := range []int64{time.Now().Add(-11 * time.Minute).Unix(), time.Now().Add(time.Minute).Unix()} {
		if _, _, err := service.BeginGitHub(context.Background(), "link", "user-id", "session-id", authTime); err != domain.ErrReauthenticationRequired {
			t.Fatalf("stale or future session error = %v, want recent authentication requirement", err)
		}
	}
}

type githubProviderStub struct{}

func (githubProviderStub) AuthorizationURL(string, string) (string, error) {
	return "https://github.com/login/oauth/authorize", nil
}
func (githubProviderStub) Exchange(context.Context, string, string, string) (GitHubProfile, error) {
	return GitHubProfile{}, nil
}
