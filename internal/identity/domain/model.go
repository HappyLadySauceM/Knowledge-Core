// Package domain contains identity invariants without HTTP or persistence dependencies.
// Package domain 保存不依赖 HTTP 与持久化技术的身份领域规则。
package domain

import (
	"errors"

	"net/mail"
	"strings"

	"unicode"
	"unicode/utf8"
)

// MaxPasswordBytes bounds password input independently of Unicode character count.
// MaxPasswordBytes 独立于 Unicode 字符数限制密码输入字节数。
const MaxPasswordBytes = 512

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
	if !utf8.ValidString(password) || length < 15 || length > 128 || len(password) > MaxPasswordBytes {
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
