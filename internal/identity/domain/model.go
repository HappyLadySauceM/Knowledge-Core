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

// DefaultInitialPassword is the public preset credential for default site initialization.
// It is not a user-chosen secret and bypasses ValidatePassword; first login requires a change.
// DefaultInitialPassword 是默认站点初始化的公开预设凭据，不属于用户自设密码，绕过
// ValidatePassword；首次登录必须修改。
const DefaultInitialPassword = "KnowledgeCore"

var (
	ErrInvalidEmail             = errors.New("invalid email address")
	ErrInvalidUsername          = errors.New("invalid username")
	ErrInvalidPassword          = errors.New("password must be between 8 and 128 characters and at most 512 bytes")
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

// NormalizeUsername returns the account uniqueness key for username sign-in.
// Usernames are lowercase, 3-64 bytes of letters, digits, dots, underscores or hyphens,
// starting and ending with a letter or digit; an empty result means no username exists.
// NormalizeUsername 返回用户名登录使用的账号唯一键。用户名为小写、3-64 字节的字母、
// 数字、点、下划线或连字符，并以字母或数字开头结尾；空结果表示账号没有用户名。
func NormalizeUsername(value string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(value))
	if len(v) < 3 || len(v) > 64 || !isASCIIWord(v) || v[0] == '-' || v[0] == '.' || v[0] == '_' {
		return "", ErrInvalidUsername
	}
	last := v[len(v)-1]
	if last == '-' || last == '.' || last == '_' {
		return "", ErrInvalidUsername
	}
	return v, nil
}

// reservedUsernames lists platform identity names that user-chosen usernames must never claim.
// Provisioned names set during initialization bypass this list, mirroring DefaultInitialPassword.
// reservedUsernames 列出用户自选用户名不得占用的平台身份名称。初始化预置的用户名绕过该清单，
// 与 DefaultInitialPassword 同理。
var reservedUsernames = map[string]struct{}{
	"admin": {}, "administrator": {}, "root": {}, "system": {}, "knowledgecore": {},
	"owner": {}, "support": {}, "security": {}, "noreply": {}, "no-reply": {},
}

// ValidateChosenUsername rejects usernames claiming reserved platform identities before a
// user-provided value is accepted; provisioned initialization names keep using NormalizeUsername.
// ValidateChosenUsername 在接受用户提供的值前拒绝占用保留平台身份的用户名；
// 初始化预置名称继续使用 NormalizeUsername。
func ValidateChosenUsername(value string) (string, error) {
	v, err := NormalizeUsername(value)
	if err != nil {
		return "", err
	}
	if _, reserved := reservedUsernames[v]; reserved {
		return "", ErrInvalidUsername
	}
	return v, nil
}

func isASCIIWord(value string) bool {
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.' || c == '_' {
			continue
		}
		return false
	}
	return true
}

// ValidatePassword applies length rules without trimming or altering user input.
// ValidatePassword 校验密码长度，不裁剪或改写用户输入。
func ValidatePassword(password string) error {
	length := utf8.RuneCountInString(password)
	if !utf8.ValidString(password) || length < 8 || length > 128 || len(password) > MaxPasswordBytes {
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
	if len(password) >= 8 {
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
