package application

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	securitycrypto "github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
)

type registrationStoreStub struct {
	Store
	token Token
	mail  OutboxMessage
}

func (s *registrationStoreStub) EmailExists(context.Context, string) (bool, error) { return false, nil }
func (s *registrationStoreStub) CreateTokenAndMail(_ context.Context, token Token, mail OutboxMessage) error {
	s.token, s.mail = token, mail
	return nil
}
func (s *registrationStoreStub) RequestReset(_ context.Context, _ string, token Token, mail OutboxMessage) error {
	s.token, s.mail = token, mail
	return nil
}

// TestRegistrationOutboxContainsEncryptedVerificationLink protects the email token delivery contract.
// TestRegistrationOutboxContainsEncryptedVerificationLink 确保验证链接正文加密后完整进入发件箱。
func TestRegistrationOutboxContainsEncryptedVerificationLink(t *testing.T) {
	store := &registrationStoreStub{}
	key := make([]byte, 32)
	service, err := New(store, nil, nil, key, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Register(context.Background(), "Alice@example.com"); err != nil {
		t.Fatal(err)
	}
	crypto := securitycrypto.NewCrypto(key)
	body, err := crypto.Open(store.mail.Body)
	if err != nil {
		t.Fatalf("decrypt queued email: %v", err)
	}
	if !strings.Contains(body, "https://app.example.com/verify-email?token=") {
		t.Fatalf("queued email does not contain the verification link: %q", body)
	}
	token := tokenFromMessage(t, body)
	if digest(token) != store.token.Hash {
		t.Fatal("verification email token does not match the stored token digest")
	}
}

// TestPasswordResetOutboxContainsEncryptedResetLink protects password recovery delivery.
// TestPasswordResetOutboxContainsEncryptedResetLink 确保密码重置链接正文加密后完整进入发件箱。
func TestPasswordResetOutboxContainsEncryptedResetLink(t *testing.T) {
	store := &registrationStoreStub{}
	key := make([]byte, 32)
	service, err := New(store, nil, nil, key, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := service.RequestPasswordReset(context.Background(), "Alice@example.com"); err != nil {
		t.Fatal(err)
	}
	body, err := securitycrypto.NewCrypto(key).Open(store.mail.Body)
	if err != nil {
		t.Fatalf("decrypt queued email: %v", err)
	}
	if !strings.Contains(body, "https://app.example.com/reset-password?token=") {
		t.Fatalf("queued email does not contain the reset link: %q", body)
	}
	if digest(tokenFromMessage(t, body)) != store.token.Hash {
		t.Fatal("reset email token does not match the stored token digest")
	}
}

func tokenFromMessage(t *testing.T, body string) string {
	t.Helper()
	for _, line := range strings.Split(body, "\n") {
		for _, word := range strings.Fields(line) {
			parsed, err := url.Parse(word)
			if err == nil && parsed.Query().Get("token") != "" {
				return parsed.Query().Get("token")
			}
		}
	}
	t.Fatal("message does not contain a one-time token URL")
	return ""
}

// TestGitHubLinkRequiresRecentAuthentication protects account linking from stale sessions.
// TestGitHubLinkRequiresRecentAuthentication 确保绑定 GitHub 必须使用近期认证的会话。
func TestGitHubLinkRequiresRecentAuthentication(t *testing.T) {
	service, err := New(&registrationStoreStub{}, nil, githubProviderStub{}, make([]byte, 32), "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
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
