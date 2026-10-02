// Package domain contains identity invariants without HTTP or persistence dependencies.
// Package domain 保存不依赖 HTTP 与持久化技术的身份领域规则。
package domain

import (
	"errors"
	"math"
	"net/mail"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalidEmail             = errors.New("invalid email address")
	ErrInvalidPassword          = errors.New("password must be between 15 and 128 characters and at most 512 bytes")
	ErrCommonPassword           = errors.New("password is too common")
	ErrInvalidToken             = errors.New("invalid or expired token")
	ErrInvalidCredentials       = errors.New("invalid credentials")
	ErrUnavailable              = errors.New("identity service unavailable")
	ErrNotFound                 = errors.New("identity record not found")
	ErrConflict                 = errors.New("identity record conflicts with existing data")
	ErrAccountLinkRequired      = errors.New("an existing account must be authenticated before linking")
	ErrInvalidDisplayName       = errors.New("invalid display name")
	ErrGitHubUnavailable        = errors.New("GitHub login is not configured")
	ErrGitHubEmailMissing       = errors.New("GitHub account requires a verified primary email")
	ErrReauthenticationRequired = errors.New("recent authentication is required")
)

var commonPasswords = map[string]struct{}{
	"passwordpassword": {}, "password1234567": {}, "password12345678": {},
	"123456789012345": {}, "1234567890123456": {}, "12345678901234567890": {},
	"qwertyuiopasdfgh": {}, "qwertyuiopasdfghjkl": {}, "adminadminadmin": {},
	"letmeinletmein12": {}, "iloveyouiloveyou": {}, "welcome123456789": {},
	"changemechangeme": {},
}

// NormalizeEmail returns the account uniqueness key used by identity workflows.
// NormalizeEmail 返回身份流程使用的邮箱唯一键。
func NormalizeEmail(email string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(email))
	if len(value) > 254 || strings.Count(value, "@") != 1 || strings.ContainsAny(value, "\r\n\t") {
		return "", ErrInvalidEmail
	}
	parts := strings.SplitN(value, "@", 2)
	if parts[0] == "" || parts[1] == "" || !strings.Contains(parts[1], ".") || strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") {
		return "", ErrInvalidEmail
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value {
		return "", ErrInvalidEmail
	}
	return value, nil
}

// ValidatePassword applies length rules without trimming or altering user input.
// ValidatePassword 校验密码长度，不裁剪或改写用户输入。
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if !utf8.ValidString(password) || length < 15 || length > 128 || len(password) > 512 {
		return ErrInvalidPassword
	}
	if isCommonPassword(strings.ToLower(password)) {
		return ErrCommonPassword
	}
	return nil
}

// ValidateDisplayName accepts bounded Unicode text while rejecting control characters.
// ValidateDisplayName 接受长度受限的 Unicode 文本，并拒绝控制字符。
func ValidateDisplayName(name string) error {
	if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 160 {
		return ErrInvalidDisplayName
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return ErrInvalidDisplayName
		}
	}
	return nil
}

func isCommonPassword(password string) bool {
	if _, found := commonPasswords[password]; found {
		return true
	}
	if len(password) >= 15 {
		allDigits := true
		allSame := true
		for i := 0; i < len(password); i++ {
			if password[i] < '0' || password[i] > '9' {
				allDigits = false
			}
			if password[i] != password[0] {
				allSame = false
			}
		}
		return allDigits || allSame
	}
	return false
}

// User is the identity aggregate root; organization membership is deliberately external.
// User 是身份聚合根；组织成员关系由独立上下文管理。
type User struct {
	ID              string
	Email           string
	DisplayName     string
	Status          string
	EmailVerifiedAt *int64
	SecurityVersion int64
}

// CanAuthenticate reports whether verification and account status permit a new session.
// CanAuthenticate 判断账号验证与状态是否允许创建新会话。
func (u User) CanAuthenticate() bool {
	return u.Status == "active" && u.EmailVerifiedAt != nil && u.SecurityVersion > 0
}

// NextSecurityVersion returns the next version used to invalidate existing sessions.
// NextSecurityVersion 返回用于失效已有会话的下一个安全版本。
func (u User) NextSecurityVersion() (User, error) {
	if u.SecurityVersion < 1 || u.SecurityVersion == math.MaxInt64 {
		return User{}, ErrConflict
	}
	u.SecurityVersion++
	return u, nil
}

// Session is a revocable server-side browser session.
// Session 表示可撤销的服务端网页会话。
type Session struct {
	ID              string
	UserID          string
	TokenHash       string
	SecurityVersion int64
	AuthTime        int64
	ExpiresAt       int64
	LastSeenAt      int64
	RevokedAt       *int64
	CSRFHash        string
}

// IsCurrentFor verifies ownership, revocation, security version, expiry, and idle lifetime.
// IsCurrentFor 校验会话归属、撤销状态、安全版本、绝对期限与闲置期限。
func (s Session) IsCurrentFor(user User, now time.Time, idleTTL time.Duration) bool {
	if s.ID == "" || s.UserID != user.ID || s.RevokedAt != nil || s.SecurityVersion != user.SecurityVersion || idleTTL <= 0 {
		return false
	}
	lastSeen := time.Unix(s.LastSeenAt, 0)
	return now.Before(time.Unix(s.ExpiresAt, 0)) && !lastSeen.After(now) && now.Sub(lastSeen) <= idleTTL
}

// ActionToken represents one single-use, purpose-bound operation credential.
// ActionToken 表示用途绑定且仅可使用一次的操作凭证。
type ActionToken struct {
	ID         string
	UserID     string
	Email      string
	Purpose    string
	Hash       string
	ExpiresAt  int64
	ConsumedAt *int64
}
