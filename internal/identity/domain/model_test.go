package domain

import (
	"errors"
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
	for _, password := range []string{"short", string(make([]byte, 513)), string(make([]byte, 14))} {
		if err := ValidatePassword(password); !errors.Is(err, ErrInvalidPassword) {
			t.Errorf("ValidatePassword(%d bytes) error = %v", len(password), err)
		}
	}
	if err := ValidatePassword("correct horse battery staple"); err != nil {
		t.Fatalf("valid passphrase rejected: %v", err)
	}
	for _, password := range []string{"passwordpassword", "1234567890123456", "aaaaaaaaaaaaaaaa"} {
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
	verified := now.Unix()
	user := User{ID: "user-id", Status: "active", EmailVerifiedAt: &verified, SecurityVersion: 3}
	session := Session{ID: "session-id", UserID: user.ID, SecurityVersion: 3, LastSeenAt: now.Add(-time.Minute).Unix(), ExpiresAt: now.Add(time.Hour).Unix()}
	if !user.CanAuthenticate() || !session.IsCurrentFor(user, now, 30*time.Minute) {
		t.Fatal("verified active user with a current session was rejected")
	}
	stale := user
	stale.SecurityVersion++
	if session.IsCurrentFor(stale, now, 30*time.Minute) {
		t.Fatal("session survived an account security-version change")
	}
	session.LastSeenAt = now.Add(-31 * time.Minute).Unix()
	if session.IsCurrentFor(user, now, 30*time.Minute) {
		t.Fatal("idle session remained valid beyond its configured lifetime")
	}
}
