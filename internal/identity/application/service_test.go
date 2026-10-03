package application

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
)

type registrationStoreStub struct {
	AccountRepository
	SessionRepository
	TokenRepository
	FlowStore
	token   domain.ActionToken
	mail    notification.PreparedEmail
	account domain.Account
}

func (s *registrationStoreStub) AccountByEmail(context.Context, string) (domain.Account, error) {
	if s.account.Snapshot().ID == "" {
		return domain.Account{}, domain.ErrNotFound
	}
	return s.account, nil
}
func (s *registrationStoreStub) Account(context.Context, string, bool) (domain.Account, error) {
	return s.account, nil
}
func (s *registrationStoreStub) LockEmail(context.Context, string) error { return nil }
func (s *registrationStoreStub) InvalidateTokens(context.Context, string, domain.TokenPurpose, time.Time) error {
	return nil
}
func (s *registrationStoreStub) InsertToken(_ context.Context, v domain.ActionToken) error {
	s.token = v
	return nil
}
func (s *registrationStoreStub) Enqueue(_ context.Context, v notification.PreparedEmail) error {
	s.mail = v
	return nil
}
func (s *registrationStoreStub) Within(ctx context.Context, fn func(Transaction) error) error {
	return fn(Transaction{Accounts: s, Sessions: s, Tokens: s, Emails: s})
}

type testPasswords struct{}

func (testPasswords) Hash(context.Context, string) (string, error)         { return "hash", nil }
func (testPasswords) Verify(context.Context, string, string) (bool, error) { return true, nil }

type emailPreparerStub struct{ command notification.EmailCommand }

func (s *emailPreparerStub) Prepare(_ context.Context, c notification.EmailCommand) (notification.PreparedEmail, error) {
	s.command = c
	return notification.PreparedEmail{ID: "email-id", Recipient: c.Recipient, Subject: "fixed subject", Ciphertext: "protected-body", AvailableAt: c.AvailableAt, ExpiresAt: c.ExpiresAt}, nil
}
func testService(t *testing.T, r *registrationStoreStub, p *emailPreparerStub, github GitHubProvider) *Service {
	t.Helper()
	s, e := New(Dependencies{Accounts: r, Sessions: r, Tokens: r, Flows: r, Work: r, Passwords: testPasswords{}, EmailPreparer: p, GitHub: github}, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

// TestRegistrationPreparesVerificationNotification protects the verification-token notification contract.
// TestRegistrationPreparesVerificationNotification 保护验证令牌通知契约。
func TestRegistrationPreparesVerificationNotification(t *testing.T) {
	r := &registrationStoreStub{}
	p := &emailPreparerStub{}
	s := testService(t, r, p, nil)
	if e := s.Register(context.Background(), "Alice@example.com"); e != nil {
		t.Fatal(e)
	}
	link := p.command.Variables["action_url"]
	if !strings.HasPrefix(link, "https://app.example.com/verify-email?token=") {
		t.Fatal("wrong verification URL")
	}
	if digest(tokenFromURL(t, link)) != string(r.token.Snapshot().Hash) {
		t.Fatal("token digest mismatch")
	}
	if r.mail.Ciphertext != "protected-body" || p.command.Template != notification.TemplateEmailVerification {
		t.Fatal("wrong template handoff")
	}
}

// TestPasswordResetPreparesResetNotification protects the reset-token notification contract.
// TestPasswordResetPreparesResetNotification 保护重置令牌通知契约。
func TestPasswordResetPreparesResetNotification(t *testing.T) {
	a, e := domain.NewAccount("00000000-0000-4000-8000-000000000001", "alice@example.com", "Alice", "hash", "", "", time.Now())
	if e != nil {
		t.Fatal(e)
	}
	r := &registrationStoreStub{account: a}
	p := &emailPreparerStub{}
	s := testService(t, r, p, nil)
	if e := s.RequestPasswordReset(context.Background(), "Alice@example.com"); e != nil {
		t.Fatal(e)
	}
	if digest(tokenFromURL(t, p.command.Variables["action_url"])) != string(r.token.Snapshot().Hash) || p.command.Template != notification.TemplatePasswordReset {
		t.Fatal("reset handoff mismatch")
	}
}
func tokenFromURL(t *testing.T, raw string) string {
	t.Helper()
	p, e := url.Parse(raw)
	if e != nil || p.Query().Get("token") == "" {
		t.Fatal("missing token")
	}
	return p.Query().Get("token")
}
func TestGitHubLinkRequiresRecentAuthentication(t *testing.T) {
	s := testService(t, &registrationStoreStub{}, &emailPreparerStub{}, githubProviderStub{})
	for _, auth := range []int64{time.Now().Add(-11 * time.Minute).Unix(), time.Now().Add(time.Minute).Unix()} {
		if _, _, e := s.BeginGitHub(context.Background(), BeginGitHubCommand{Intent: "link", UserID: "user", SessionID: "session", AuthTime: auth}); !errors.Is(e, domain.ErrReauthenticationRequired) {
			t.Fatalf("unexpected error: %v", e)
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
