package domain

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"
)

// TestNormalizeEmailCanonicalizesCaseAndOuterSpace verifies account-key normalization without provider-specific rewrites.
// TestNormalizeEmailCanonicalizesCaseAndOuterSpace 验证邮箱唯一键规范化且不套用提供商特有规则。
func TestNormalizeEmailCanonicalizesCaseAndOuterSpace(t *testing.T) {
	got, err := NormalizeEmail("  Alice+docs@Example.COM ")
	if err != nil || got != "alice+docs@example.com" {
		t.Fatalf("NormalizeEmail() = %q, %v", got, err)
	}
	for _, value := range []string{"", "a@b", "a@@b.com", "@example.com", "a@exam\nple.com", "User <a@example.com>"} {
		if _, err := NormalizeEmail(value); !errors.Is(err, ErrInvalidEmail) {
			t.Errorf("NormalizeEmail(%q) error = %v", value, err)
		}
	}
}

// TestValidatePasswordEnforcesBoundariesAndCommonPasswordRejection protects password policy limits.
// TestValidatePasswordEnforcesBoundariesAndCommonPasswordRejection 验证密码边界并拒绝常见弱口令。
func TestValidatePasswordEnforcesBoundariesAndCommonPasswordRejection(t *testing.T) {
	for _, password := range []string{"short", string(make([]byte, 513)), string(make([]byte, 7))} {
		if err := ValidatePassword(password); !errors.Is(err, ErrInvalidPassword) {
			t.Errorf("ValidatePassword(%d bytes) error = %v", len(password), err)
		}
	}
	if err := ValidatePassword("correct horse battery staple"); err != nil {
		t.Fatalf("valid passphrase rejected: %v", err)
	}
	if err := ValidatePassword("aa1aa1aa1"); err != nil {
		t.Fatalf("mixed eight-character password rejected: %v", err)
	}
	for _, password := range []string{"passwordpassword", "1234567890123456", "aaaaaaaaaaaaaaaa", "12345678", "aaaaaaaa"} {
		if err := ValidatePassword(password); !errors.Is(err, ErrCommonPassword) {
			t.Errorf("common password %q error = %v", password, err)
		}
	}
}

// TestValidateDisplayNameAcceptsUnicodeAndRejectsControls protects stored profile text.
// TestValidateDisplayNameAcceptsUnicodeAndRejectsControls 确保用户名称支持 Unicode 并拒绝控制字符。
func TestValidateDisplayNameAcceptsUnicodeAndRejectsControls(t *testing.T) {
	if err := ValidateDisplayName("知识用户"); err != nil {
		t.Fatalf("valid Unicode display name rejected: %v", err)
	}
	if err := ValidateDisplayName("line\nbreak"); !errors.Is(err, ErrInvalidDisplayName) {
		t.Fatalf("control character error = %v, want invalid display name", err)
	}
}

// TestSessionCurrentForEnforcesSecurityVersionAndIdleExpiry protects domain session validity.
// TestSessionCurrentForEnforcesSecurityVersionAndIdleExpiry 确保领域会话校验安全版本与闲置期限。
func TestSessionCurrentForEnforcesSecurityVersionAndIdleExpiry(t *testing.T) {
	now := time.Now().UTC()
	a, e := NewAccount("00000000-0000-4000-8000-000000000001", "user@example.com", "", "Example", "hash", "", "", false, now)
	if e != nil {
		t.Fatal(e)
	}
	state := SessionState{ID: "00000000-0000-4000-8000-000000000002", UserID: a.Snapshot().ID, SecurityVersion: 1, AuthTime: now.Add(-time.Hour).Unix(), LastSeenAt: now.Add(-time.Minute).Unix(), CreatedAt: now.Add(-time.Hour).Unix(), ExpiresAt: now.Add(time.Hour).Unix(), TokenHash: Digest(strings.Repeat("a", 64)), CSRFHash: Digest(strings.Repeat("b", 64))}
	session, e := RestoreSession(state)
	if e != nil {
		t.Fatal(e)
	}
	if !session.IsCurrentFor(a, now, 30*time.Minute) {
		t.Fatal("current session rejected")
	}
	if e := a.ResetPassword("next"); e != nil {
		t.Fatal(e)
	}
	if session.IsCurrentFor(a, now, 30*time.Minute) {
		t.Fatal("session survived account change")
	}
	state.SecurityVersion = 2
	state.LastSeenAt = now.Add(-31 * time.Minute).Unix()
	session, e = RestoreSession(state)
	if e != nil {
		t.Fatal(e)
	}
	if session.IsCurrentFor(a, now, 30*time.Minute) {
		t.Fatal("idle expiry ignored")
	}
}
func TestAccountSnapshotAndCredentialInvariants(t *testing.T) {
	now := time.Now()
	a, e := NewAccount("00000000-0000-4000-8000-000000000001", "user@example.com", "", "Example", "", "subject", "", false, now)
	if e != nil {
		t.Fatal(e)
	}
	if e := a.UnbindExternal("github", nil); !errors.Is(e, ErrConflict) {
		t.Fatal("last credential removed")
	}
	v := a.Snapshot()
	*v.VerifiedAt = 0
	if !a.CanAuthenticate() {
		t.Fatal("snapshot mutated aggregate")
	}
	if e := a.BindGitHub("second", ""); !errors.Is(e, ErrConflict) {
		t.Fatal("second binding accepted")
	}
	v = a.Snapshot()
	v.SecurityVersion = math.MaxInt64
	a, e = RestoreAccount(v)
	if e != nil {
		t.Fatal(e)
	}
	if e := a.ResetPassword("hash"); !errors.Is(e, ErrConflict) {
		t.Fatal("version overflow accepted")
	}
}
func TestTokenPurposeExpiryAndSingleConsumption(t *testing.T) {
	now := time.Now()
	v := TokenState{ID: "00000000-0000-4000-8000-000000000001", Email: "user@example.com", Purpose: EmailVerification, Hash: Digest(strings.Repeat("a", 64)), ExpiresAt: now.Add(time.Hour).Unix()}
	token, e := RestoreToken(v)
	if e != nil {
		t.Fatal(e)
	}
	if e := token.Consume(PasswordReset, now); !errors.Is(e, ErrInvalidToken) {
		t.Fatal("purpose confusion")
	}
	if e := token.Consume(EmailVerification, now); e != nil {
		t.Fatal(e)
	}
	if e := token.Consume(EmailVerification, now); !errors.Is(e, ErrInvalidToken) {
		t.Fatal("replay accepted")
	}
	token, e = RestoreToken(v)
	if e != nil {
		t.Fatal(e)
	}
	if e := token.Consume(EmailVerification, time.Unix(v.ExpiresAt, 0)); !errors.Is(e, ErrInvalidToken) {
		t.Fatal("expiry boundary accepted")
	}
}
func TestAdmissionUsesStableCreationOrder(t *testing.T) {
	items := make([]SessionState, 11)
	for i := range items {
		items[i] = SessionState{ID: SessionID(fmt.Sprintf("%02d", 10-i)), CreatedAt: 100}
	}
	got := SessionAdmissionPolicy(items)
	if len(got) != 2 || got[0] != "00" || got[1] != "01" {
		t.Fatalf("wrong evictions: %v", got)
	}
	if items[0].ID != "10" {
		t.Fatal("policy mutated input")
	}
}

// TestNormalizeUsernameCanonicalizesSignInKey verifies username sign-in normalization.
// TestNormalizeUsernameCanonicalizesSignInKey 验证用户名登录唯一键规范化。
func TestNormalizeUsernameCanonicalizesSignInKey(t *testing.T) {
	got, err := NormalizeUsername("  Knowledge.Core_1 ")
	if err != nil || got != "knowledge.core_1" {
		t.Fatalf("NormalizeUsername() = %q, %v", got, err)
	}
	for _, value := range []string{"", "ab", "..", "-abc", "abc-", "under_score ending ", "user@name", "用户名", strings.Repeat("a", 65)} {
		if _, err := NormalizeUsername(value); !errors.Is(err, ErrInvalidUsername) {
			t.Fatalf("NormalizeUsername(%q) error = %v", value, err)
		}
	}
}

// TestAccountMustChangePasswordLifecycle protects the forced first-login password change.
// TestAccountMustChangePasswordLifecycle 保护强制首次登录改密的生命周期。
func TestAccountMustChangePasswordLifecycle(t *testing.T) {
	now := time.Now()
	a, e := NewAccount("00000000-0000-4000-8000-000000000001", "user@example.com", "", "Example", "hash", "", "", true, now)
	if e != nil {
		t.Fatal(e)
	}
	if !a.Snapshot().MustChangePassword {
		t.Fatal("preset credential lost the forced change flag")
	}
	if _, e := NewAccount("00000000-0000-4000-8000-000000000001", "user@example.com", "", "Example", "", "subject", "", true, now); !errors.Is(e, ErrConflict) {
		t.Fatal("external-only account accepted a forced password change", e)
	}
	if e := a.ChangePassword(1, "hash", "next"); e != nil {
		t.Fatal(e)
	}
	if a.Snapshot().MustChangePassword {
		t.Fatal("password change kept the forced change flag")
	}
	restored, e := NewAccount("00000000-0000-4000-8000-000000000001", "user@example.com", "", "Example", "hash", "", "", true, now)
	if e != nil {
		t.Fatal(e)
	}
	if e := restored.ResetPassword("next"); e != nil {
		t.Fatal(e)
	}
	if restored.Snapshot().MustChangePassword {
		t.Fatal("password reset kept the forced change flag")
	}
}
