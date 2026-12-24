package domain

import (
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"time"
)

type AccountID string
type SessionID string
type TokenID string
type Email string
type Digest string
type AccountStatus string
type TokenPurpose string

const (
	AccountActive     AccountStatus = "active"
	AccountDisabled   AccountStatus = "disabled"
	EmailVerification TokenPurpose  = "email-verification"
	PasswordReset     TokenPurpose  = "password-reset"
)

// ValidID recognizes canonical UUID identifiers at the domain boundary.
// ValidID 在领域边界识别标准 UUID 标识。
func ValidID(id string) bool {
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		return false
	}
	b, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	return err == nil && len(b) == 16 && id != "00000000-0000-0000-0000-000000000000"
}

func NewEmail(value string) (Email, error) { v, err := NormalizeEmail(value); return Email(v), err }
func NewDigest(value string) (Digest, error) {
	b, err := hex.DecodeString(value)
	if err != nil || len(b) != 32 {
		return "", ErrInvalidToken
	}
	return Digest(value), nil
}

// AccountState is a detached persistence snapshot; it is not a public contract.
// AccountState 是独立的持久化快照，不是公开契约。
type AccountState struct {
	ID                                       AccountID
	Email                                    Email
	Username                                 string
	DisplayName                              string
	Status                                   AccountStatus
	VerifiedAt                               *int64
	ReaderRegistration                       bool
	SecurityVersion                          int64
	PasswordHash, GitHubSubject, GitHubEmail string
	Others                                   [3]External
	MustChangePassword                       bool
}

// Account owns credentials and security-version transitions.
// Account 管理凭据与安全版本变化。
type Account struct {
	state                 AccountState
	loadedSecurityVersion int64
}

// RestoreAccount validates persisted structure and copies pointer state; disabled accounts remain restorable.
// RestoreAccount 校验持久化结构并复制指针状态；禁用账号仍可恢复。
func RestoreAccount(v AccountState) (Account, error) {
	if !ValidID(string(v.ID)) || v.SecurityVersion < 1 || (v.Status != AccountActive && v.Status != AccountDisabled) {
		return Account{}, ErrConflict
	}
	email, err := NewEmail(string(v.Email))
	if (err != nil || email != v.Email) && !(v.ReaderRegistration && v.Email == "" && v.VerifiedAt == nil && v.Username != "") {
		return Account{}, ErrInvalidEmail
	}
	if err := ValidateDisplayName(v.DisplayName); err != nil {
		return Account{}, err
	}
	if v.VerifiedAt != nil && *v.VerifiedAt <= 0 {
		return Account{}, ErrConflict
	}
	if v.PasswordHash == "" && len(v.Credentials()) == 0 {
		return Account{}, ErrConflict
	}
	seen := map[string]bool{}
	for _, x := range v.Credentials() {
		if !ValidProvider(x.provider) || seen[x.provider] {
			return Account{}, ErrConflict
		}
		seen[x.provider] = true
	}
	if v.MustChangePassword && v.PasswordHash == "" {
		return Account{}, ErrConflict
	}
	if v.Username != "" {
		if _, err := NormalizeUsername(v.Username); err != nil || v.Username == string(v.Email) {
			return Account{}, ErrInvalidUsername
		}
	}
	return Account{state: cloneAccount(v), loadedSecurityVersion: v.SecurityVersion}, nil
}

// NewAccount creates a verified account after its registration or external verification flow succeeded.
// Accounts provisioned with preset credentials must set mustChangePassword to force a first-login change.
// NewAccount 在注册验证或外部验证流程成功后创建已验证账号。
// 以预设凭据开通的账号必须设置 mustChangePassword，强制首次登录修改密码。
func NewAccount(id AccountID, email Email, username, name, password, subject, externalEmail string, mustChangePassword bool, now time.Time) (Account, error) {
	verified := now.Unix()
	return RestoreAccount(AccountState{ID: id, Email: email, Username: username, DisplayName: name, Status: AccountActive, VerifiedAt: &verified, SecurityVersion: 1, PasswordHash: password, GitHubSubject: subject, GitHubEmail: externalEmail, MustChangePassword: mustChangePassword})
}

func cloneAccount(v AccountState) AccountState {
	if v.VerifiedAt != nil {
		n := *v.VerifiedAt
		v.VerifiedAt = &n
	}
	return v
}
func (a Account) Snapshot() AccountState { return cloneAccount(a.state) }

// LoadedSecurityVersion is the immutable version observed on restoration, used by conditional persistence.
// LoadedSecurityVersion 是恢复时读取的不可变版本，用于持久化条件更新。
func (a Account) LoadedSecurityVersion() int64 { return a.loadedSecurityVersion }

func (a Account) CanAuthenticate() bool {
	return a.state.Status == AccountActive && (a.state.VerifiedAt != nil || a.state.ReaderRegistration) && a.state.SecurityVersion > 0
}
func (a *Account) bumpVersion() error {
	if a.state.SecurityVersion < 1 || a.state.SecurityVersion == math.MaxInt64 {
		return ErrConflict
	}
	a.state.SecurityVersion++
	return nil
}

// ChangeUsername changes credentials only after the application verified the expected snapshot.
// ChangeUsername 在应用确认预期快照后更新可选的用户名。
// The username is a sign-in identifier, so the security version advances and existing sessions
// are invalidated; credentials and password state are untouched.
// 用户名是登录标识，因此递增安全版本并使既有会话失效；凭据与密码状态不受影响。
func (a *Account) ChangeUsername(expectedVersion int64, username string) error {
	if !a.CanAuthenticate() || a.state.SecurityVersion != expectedVersion {
		return ErrConflict
	}
	normalized, err := NormalizeUsername(username)
	if err != nil {
		return err
	}
	if normalized == string(a.state.Email) {
		return ErrInvalidUsername
	}
	a.state.Username = normalized
	return a.bumpVersion()
}

// ChangePassword changes credentials only after the application verified the expected snapshot.
// ChangePassword 仅在应用确认预期快照后修改凭据。
func (a *Account) ChangePassword(expectedVersion int64, expectedHash, next string) error {
	if !a.CanAuthenticate() || a.state.SecurityVersion != expectedVersion || a.state.PasswordHash != expectedHash {
		return ErrInvalidCredentials
	}
	if next == "" {
		return ErrInvalidPassword
	}
	if err := a.bumpVersion(); err != nil {
		return err
	}
	a.state.PasswordHash = next
	a.state.MustChangePassword = false
	return nil
}

// ResetPassword advances the security version before replacing a verified account's credential.
// ResetPassword 在替换已验证账号凭据前递增安全版本。
func (a *Account) ResetPassword(next string) error {
	if !a.CanAuthenticate() || next == "" {
		return ErrInvalidToken
	}
	if err := a.bumpVersion(); err != nil {
		return err
	}
	a.state.PasswordHash = next
	a.state.MustChangePassword = false
	return nil
}

// BindGitHub adds the single external credential and invalidates older security versions.
// BindGitHub 添加唯一外部凭据，并使旧安全版本失效。
func (a *Account) BindGitHub(subject, email string) error {
	if !a.CanAuthenticate() || subject == "" || a.state.GitHubSubject != "" {
		return ErrConflict
	}
	if err := a.bumpVersion(); err != nil {
		return err
	}
	a.state.GitHubSubject, a.state.GitHubEmail = subject, email
	return nil
}

// UnbindGitHub rejects removal of the last credential without changing account state.
// UnbindGitHub 拒绝删除最后一种凭据，失败时不改变账号状态。
func (a *Account) UnbindGitHub() error {
	if !a.CanAuthenticate() || a.state.GitHubSubject == "" || a.state.PasswordHash == "" {
		return ErrConflict
	}
	if err := a.bumpVersion(); err != nil {
		return err
	}
	a.state.GitHubSubject, a.state.GitHubEmail = "", ""
	return nil
}

type SessionState struct {
	ID                                                          SessionID
	UserID                                                      AccountID
	TokenHash, CSRFHash                                         Digest
	SecurityVersion, AuthTime, ExpiresAt, LastSeenAt, CreatedAt int64
	RevokedAt                                                   *int64
}

type Session struct{ state SessionState }

// NewSession creates a fresh, unrevoked session; restoration accepts historical states.
// NewSession 创建全新未撤销会话；恢复入口允许历史状态。
func NewSession(v SessionState, now time.Time) (Session, error) {
	if v.RevokedAt != nil || v.CreatedAt != now.Unix() || v.AuthTime != now.Unix() || v.LastSeenAt != now.Unix() || v.ExpiresAt <= now.Unix() {
		return Session{}, ErrInvalidToken
	}
	return RestoreSession(v)
}

// RestoreSession accepts expired or revoked history but rejects malformed identifiers, digests and timelines.
// RestoreSession 允许过期或撤销的历史状态，但拒绝畸形标识、摘要及时间关系。
func RestoreSession(v SessionState) (Session, error) {
	if !ValidID(string(v.ID)) || !ValidID(string(v.UserID)) || v.SecurityVersion < 1 || v.AuthTime <= 0 || v.CreatedAt <= 0 || v.LastSeenAt < v.AuthTime || v.ExpiresAt <= v.AuthTime {
		return Session{}, ErrInvalidToken
	}
	if _, err := NewDigest(string(v.TokenHash)); err != nil {
		return Session{}, err
	}
	if _, err := NewDigest(string(v.CSRFHash)); err != nil {
		return Session{}, err
	}
	if v.RevokedAt != nil {
		n := *v.RevokedAt
		v.RevokedAt = &n
	}
	return Session{state: v}, nil
}
func (s Session) Snapshot() SessionState {
	v := s.state
	if v.RevokedAt != nil {
		n := *v.RevokedAt
		v.RevokedAt = &n
	}
	return v
}

// IsCurrentFor requires account ownership, a live security version and both absolute and idle deadlines.
// IsCurrentFor 同时要求账号归属、安全版本有效，以及绝对期限和闲置期限有效。
func (s Session) IsCurrentFor(a Account, now time.Time, idle time.Duration) bool {
	v := a.state
	t := s.state
	return a.CanAuthenticate() && t.UserID == v.ID && t.RevokedAt == nil && t.SecurityVersion == v.SecurityVersion && idle > 0 && now.Unix() < t.ExpiresAt && t.LastSeenAt <= now.Unix() && now.Sub(time.Unix(t.LastSeenAt, 0)) <= idle
}
func (s *Session) Renew(now time.Time) error {
	if s.state.RevokedAt != nil || now.Unix() < s.state.LastSeenAt || now.Unix() >= s.state.ExpiresAt {
		return ErrInvalidToken
	}
	s.state.LastSeenAt = now.Unix()
	return nil
}
func (s *Session) Revoke(now time.Time) {
	if s.state.RevokedAt == nil {
		n := now.Unix()
		s.state.RevokedAt = &n
	}
}
func (s *Session) RotateCSRF(value Digest) error {
	if _, err := NewDigest(string(value)); err != nil {
		return err
	}
	if s.state.RevokedAt != nil {
		return ErrInvalidToken
	}
	s.state.CSRFHash = value
	return nil
}

type TokenState struct {
	Pending    string
	ID         TokenID
	UserID     AccountID
	Email      Email
	Purpose    TokenPurpose
	Hash       Digest
	ExpiresAt  int64
	ConsumedAt *int64
}
type ActionToken struct{ state TokenState }

// NewToken creates an unconsumed token whose deadline is still in the future.
// NewToken 创建尚未消费且期限仍在未来的令牌。
func NewToken(v TokenState, now time.Time) (ActionToken, error) {
	if v.ConsumedAt != nil || v.ExpiresAt <= now.Unix() {
		return ActionToken{}, ErrInvalidToken
	}
	return RestoreToken(v)
}

// RestoreToken validates token structure while preserving consumed or expired history.
// RestoreToken 校验令牌结构，同时保留已消费或过期的历史状态。
func RestoreToken(v TokenState) (ActionToken, error) {
	if !ValidID(string(v.ID)) || (v.UserID != "" && !ValidID(string(v.UserID))) || v.ExpiresAt <= 0 || (v.Purpose != EmailVerification && v.Purpose != PasswordReset) || (v.Purpose == PasswordReset && v.UserID == "") {
		return ActionToken{}, ErrInvalidToken
	}
	if email, err := NewEmail(string(v.Email)); (err != nil || email != v.Email) && !(v.Email == "" && v.Purpose == PasswordReset) {
		return ActionToken{}, ErrInvalidEmail
	}
	if _, err := NewDigest(string(v.Hash)); err != nil {
		return ActionToken{}, err
	}
	if v.ConsumedAt != nil {
		n := *v.ConsumedAt
		v.ConsumedAt = &n
	}
	return ActionToken{state: v}, nil
}
func (t ActionToken) Snapshot() TokenState {
	v := t.state
	if v.ConsumedAt != nil {
		n := *v.ConsumedAt
		v.ConsumedAt = &n
	}
	return v
}

// Consume records one successful use only when purpose and deadline match.
// Consume 仅在用途和期限匹配时记录一次成功使用。
func (t *ActionToken) Consume(purpose TokenPurpose, now time.Time) error {
	if t.state.Purpose != purpose || t.state.ConsumedAt != nil || now.Unix() >= t.state.ExpiresAt {
		return ErrInvalidToken
	}
	n := now.Unix()
	t.state.ConsumedAt = &n
	return nil
}

// SessionAdmissionPolicy returns a deterministic eviction set before adding a session.
// SessionAdmissionPolicy 在增加会话前返回确定性的淘汰集合。
func SessionAdmissionPolicy(sessions []SessionState) []SessionID {
	items := append([]SessionState(nil), sessions...)
	sort.Slice(items, func(i, j int) bool {
		if items[i].CreatedAt == items[j].CreatedAt {
			return items[i].ID < items[j].ID
		}
		return items[i].CreatedAt < items[j].CreatedAt
	})
	if len(items) < 10 {
		return []SessionID{}
	}
	ids := make([]SessionID, len(items)-9)
	for i := range ids {
		ids[i] = items[i].ID
	}
	return ids
}

// NewReader creates a password account without claiming email ownership.
// NewReader 创建可用密码登录但未验证邮箱归属的读者账号。
func NewReader(id AccountID, email Email, username, hash string) (Account, error) {
	name, err := ValidateChosenUsername(username)
	if err != nil {
		return Account{}, err
	}
	display := name
	if len(display) > 32 {
		display = display[:32]
	}
	return RestoreAccount(AccountState{ID: id, Email: email, Username: name, DisplayName: display, PasswordHash: hash, Status: AccountActive, SecurityVersion: 1, ReaderRegistration: true})
}

func (a *Account) Rename(name string) error {
	name = strings.TrimSpace(name)
	if ValidateDisplayName(name) != nil || len([]rune(name)) > 32 {
		return ErrInvalidDisplayName
	}
	a.state.DisplayName = name
	return nil
}
