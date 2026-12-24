package application

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	security "github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

const (
	// OAuthLogin starts account authentication.
	// OAuthLogin 发起账号认证。
	OAuthLogin = "login"
	// OAuthLink binds an external credential.
	// OAuthLink 绑定外部凭据。
	OAuthLink = "link"
	// OAuthReauthenticate renews recent authentication.
	// OAuthReauthenticate 更新近期认证。
	OAuthReauthenticate  = "reauthenticate"
	secretLength         = 43
	maxActionTokenLength = 128
	maxOAuthCodeLength   = 2048
	oauthScope           = "read:user user:email"
	// OAuthFlowTTL bounds authorization state and its browser cookie.
	// OAuthFlowTTL 限制授权状态及其浏览器 Cookie 的有效期。
	OAuthFlowTTL         = 10 * time.Minute
	recentAuthWindow     = 10 * time.Minute
	sessionRenewInterval = time.Minute
	verificationTTL      = 24 * time.Hour
	passwordResetTTL     = 30 * time.Minute
)

type Service struct {
	provider        string
	providerVersion int64
	deps            Dependencies
	webURL          string
	idleTTL, maxTTL time.Duration
}

// New creates a service whose writes are coordinated by an explicit unit of work.
// New 创建由显式工作单元协调写入的服务。
func New(deps Dependencies, webURL string, idle, max time.Duration) (*Service, error) {
	if deps.Accounts == nil || deps.Sessions == nil || deps.Tokens == nil || deps.Flows == nil || deps.Work == nil || deps.Passwords == nil || deps.EmailPreparer == nil || idle < time.Second || max < idle {
		return nil, errors.New("invalid identity dependencies")
	}
	return &Service{deps: deps, webURL: strings.TrimRight(webURL, "/"), idleTTL: idle, maxTTL: max}, nil
}
func userResult(a domain.Account) User {
	v := a.Snapshot()
	return User{ID: string(v.ID), Username: v.Username, Email: string(v.Email), DisplayName: v.DisplayName, Status: string(v.Status), EmailVerifiedAt: v.VerifiedAt, SecurityVersion: v.SecurityVersion, MustChangePassword: v.MustChangePassword}
}
func sessionResult(s domain.Session) Session {
	v := s.Snapshot()
	return Session{ID: string(v.ID), UserID: string(v.UserID), AuthTime: v.AuthTime, ExpiresAt: v.ExpiresAt, LastSeenAt: v.LastSeenAt, CSRFHash: string(v.CSRFHash)}
}

type sessionSeed struct {
	id, raw, csrf string
	now           time.Time
}

func prepareSession() (sessionSeed, error) {
	id, err := security.NewID()
	if err != nil {
		return sessionSeed{}, err
	}
	raw, err := randomSecret()
	if err != nil {
		return sessionSeed{}, err
	}
	csrf, err := randomSecret()
	return sessionSeed{id: id, raw: raw, csrf: csrf, now: time.Now().UTC()}, err
}

// issue applies admission and replacement inside the caller's transaction.
// issue 在调用方事务中执行会话准入和替换。
func (s *Service) issue(ctx context.Context, tx Transaction, a domain.Account, seed sessionSeed, oldID string) (AuthenticationResult, error) {
	if !a.CanAuthenticate() {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	if oldID != "" {
		old, err := tx.Sessions.Session(ctx, oldID, true)
		if err != nil {
			return AuthenticationResult{}, err
		}
		if old.Snapshot().UserID != a.Snapshot().ID {
			return AuthenticationResult{}, domain.ErrInvalidToken
		}
		old.Revoke(seed.now)
		if err := tx.Sessions.SaveSession(ctx, old); err != nil {
			return AuthenticationResult{}, err
		}
	}
	current, err := tx.Sessions.ActiveSessions(ctx, string(a.Snapshot().ID), seed.now, s.idleTTL)
	if err != nil {
		return AuthenticationResult{}, err
	}
	states := make([]domain.SessionState, len(current))
	byID := map[domain.SessionID]domain.Session{}
	for i, v := range current {
		states[i] = v.Snapshot()
		byID[states[i].ID] = v
	}
	for _, id := range domain.SessionAdmissionPolicy(states) {
		v := byID[id]
		v.Revoke(seed.now)
		if err := tx.Sessions.SaveSession(ctx, v); err != nil {
			return AuthenticationResult{}, err
		}
	}
	v := a.Snapshot()
	session, err := domain.NewSession(domain.SessionState{ID: domain.SessionID(seed.id), UserID: v.ID, TokenHash: domain.Digest(digest(seed.raw)), CSRFHash: domain.Digest(digest(seed.csrf)), SecurityVersion: v.SecurityVersion, AuthTime: seed.now.Unix(), LastSeenAt: seed.now.Unix(), CreatedAt: seed.now.Unix(), ExpiresAt: seed.now.Add(s.maxTTL).Unix()}, seed.now)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if err := tx.Sessions.InsertSession(ctx, session); err != nil {
		return AuthenticationResult{}, err
	}
	return AuthenticationResult{User: userResult(a), Session: sessionResult(session), SessionToken: seed.raw, CSRFToken: seed.csrf}, nil
}
func (s *Service) Register(ctx context.Context, email string) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Register")
	defer func() { finish(retErr) }()
	return s.requestToken(ctx, email, domain.EmailVerification)
}
func (s *Service) ResendVerification(ctx context.Context, email string) (retErr error) {
	ctx, finish := s.startTrace(ctx, "ResendVerification")
	defer func() { finish(retErr) }()
	return s.Register(ctx, email)
}
func (s *Service) RequestPasswordReset(ctx context.Context, email string) (retErr error) {
	ctx, finish := s.startTrace(ctx, "RequestPasswordReset")
	defer func() { finish(retErr) }()
	return s.requestToken(ctx, email, domain.PasswordReset)
}
func (s *Service) requestToken(ctx context.Context, email string, purpose domain.TokenPurpose) error {
	normalized, err := domain.NewEmail(email)
	if err != nil {
		if purpose == domain.PasswordReset {
			return nil
		}
		return err
	}
	var account domain.Account
	a, err := s.deps.Accounts.AccountByEmail(ctx, string(normalized))
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return dependencyError("lookup account", err)
	}
	if purpose == domain.EmailVerification && err == nil {
		return nil
	}
	if purpose == domain.PasswordReset {
		if normalized == domain.BootstrapEmail || err != nil || !a.CanAuthenticate() || a.Snapshot().VerifiedAt == nil {
			return nil
		}
		account = a
	}
	raw, err := randomSecret()
	if err != nil {
		return err
	}
	id, err := security.NewID()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	expiry := now.Add(verificationTTL)
	template := notification.TemplateEmailVerification
	path := "/verify-email"
	if purpose == domain.PasswordReset {
		expiry = now.Add(passwordResetTTL)
		template = notification.TemplatePasswordReset
		path = "/reset-password"
	}
	mail, err := s.deps.EmailPreparer.Prepare(ctx, notification.EmailCommand{Template: template, Recipient: string(normalized), Variables: map[string]string{"action_url": s.webURL + path + "?token=" + url.QueryEscape(raw)}, AvailableAt: now, ExpiresAt: expiry})
	if err != nil {
		return dependencyError("prepare email", err)
	}
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if purpose == domain.PasswordReset {
			locked, err := tx.Accounts.Account(ctx, string(account.Snapshot().ID), true)
			if err != nil {
				return err
			}
			if !locked.CanAuthenticate() || locked.Snapshot().VerifiedAt == nil || locked.Snapshot().Email != normalized {
				return nil
			}
			account = locked
		} else {
			if err := tx.Accounts.LockEmail(ctx, string(normalized)); err != nil {
				return err
			}
			if _, err := tx.Accounts.AccountByEmail(ctx, string(normalized)); err == nil {
				return nil
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		if purpose == domain.PasswordReset {
			if err := tx.Tokens.InvalidateTokens(ctx, string(account.Snapshot().ID), purpose, now); err != nil {
				return err
			}
		}
		token, err := domain.NewToken(domain.TokenState{ID: domain.TokenID(id), UserID: account.Snapshot().ID, Email: normalized, Purpose: purpose, Hash: domain.Digest(digest(raw)), ExpiresAt: expiry.Unix()}, now)
		if err != nil {
			return err
		}
		if err := tx.Tokens.InsertToken(ctx, token); err != nil {
			return err
		}
		return tx.Emails.Enqueue(ctx, mail)
	})
	return dependencyError("queue operation email", err)
}
func (s *Service) ConfirmRegistration(ctx context.Context, in ConfirmRegistrationCommand) (returnedUser User, retErr error) {
	ctx, finish := s.startTrace(ctx, "ConfirmRegistration")
	defer func() { finish(retErr) }()
	token, password, name := in.Token, in.Password, in.DisplayName
	if token == "" || len(token) > maxActionTokenLength {
		return User{}, domain.ErrInvalidToken
	}
	if err := domain.ValidatePassword(password); err != nil {
		return User{}, err
	}
	name = strings.TrimSpace(name)
	if err := domain.ValidateDisplayName(name); err != nil {
		return User{}, err
	}
	hash, err := s.deps.Passwords.Hash(ctx, password)
	if err != nil {
		return User{}, err
	}
	id, err := security.NewID()
	if err != nil {
		return User{}, err
	}
	lookup, err := s.deps.Tokens.Token(ctx, digest(token), false)
	if err != nil {
		return User{}, tokenError(err)
	}
	var result User
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if err := tx.Accounts.LockEmail(ctx, string(lookup.Snapshot().Email)); err != nil {
			return err
		}
		t, err := tx.Tokens.Token(ctx, digest(token), true)
		if err != nil {
			return tokenError(err)
		}
		now := time.Now().UTC()
		if err := t.Consume(domain.EmailVerification, now); err != nil {
			return err
		}
		a, err := domain.NewAccount(domain.AccountID(id), t.Snapshot().Email, "", name, hash, "", "", false, now)
		if err != nil {
			return err
		}
		if err := tx.Accounts.InsertAccount(ctx, a); err != nil {
			return err
		}
		if err := tx.Tokens.SaveToken(ctx, t); err != nil {
			return err
		}
		if err := tx.Tokens.InvalidateTokens(ctx, string(t.Snapshot().Email), domain.EmailVerification, now); err != nil {
			return err
		}
		result = userResult(a)
		return nil
	})
	if err != nil {
		return User{}, dependencyError("confirm registration", err)
	}
	return result, nil
}
func tokenError(err error) error {
	if errors.Is(err, domain.ErrNotFound) {
		return domain.ErrInvalidToken
	}
	return dependencyError("token lookup", err)
}
func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "ResetPassword")
	defer func() { finish(retErr) }()
	token, password := in.Token, in.Password
	if token == "" || len(token) > maxActionTokenLength {
		return domain.ErrInvalidToken
	}
	if err := domain.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.deps.Passwords.Hash(ctx, password)
	if err != nil {
		return err
	}
	lookup, err := s.deps.Tokens.Token(ctx, digest(token), false)
	if err != nil {
		return tokenError(err)
	}
	v := lookup.Snapshot()
	if v.Purpose != domain.PasswordReset {
		return domain.ErrInvalidToken
	}
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, string(v.UserID), true)
		if err != nil {
			return tokenError(err)
		}
		t, err := tx.Tokens.Token(ctx, digest(token), true)
		if err != nil {
			return tokenError(err)
		}
		now := time.Now().UTC()
		if err := t.Consume(domain.PasswordReset, now); err != nil {
			return err
		}
		if err := a.ResetPassword(hash); err != nil {
			return err
		}
		if err := tx.Accounts.SaveAccount(ctx, a); err != nil {
			return err
		}
		if err := tx.Tokens.SaveToken(ctx, t); err != nil {
			return err
		}
		return tx.Tokens.InvalidateTokens(ctx, string(v.UserID), domain.PasswordReset, now)
	})
	if err == nil && s.deps.Security != nil {
		s.Track(ctx, in.Source, SecurityEvent{UserID: string(v.UserID), Kind: "password", Detail: "reset"})
	}
	return dependencyError("reset password", err)
}

// SetUsername assigns or replaces the optional sign-in username under optimistic concurrency.
// The security version advances so existing sessions re-authenticate; the username never touches
// credentials and duplicate names are rejected by the global unique index.
// SetUsername 在乐观并发下设置或替换可选的用户名。安全版本递增使既有会话重新认证；
// 用户名不触碰凭据，重复名称由全局唯一索引拒绝。
func (s *Service) SetUsername(ctx context.Context, in SetUsernameCommand) (returnedUser User, retErr error) {
	ctx, finish := s.startTrace(ctx, "SetUsername")
	defer func() { finish(retErr) }()
	if !domain.ValidID(in.UserID) {
		return User{}, domain.ErrNotFound
	}
	if _, err := domain.ValidateChosenUsername(in.Username); err != nil {
		return User{}, err
	}
	var result User
	err := s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, in.UserID, true)
		if err != nil {
			return err
		}
		if err := a.ChangeUsername(in.ExpectedVersion, in.Username); err != nil {
			return err
		}
		if err := tx.Accounts.SaveAccount(ctx, a); err != nil {
			return err
		}
		result = userResult(a)
		if tx.Audit == nil {
			return nil
		}
		return tx.Audit.Record(ctx, AuditRecord{ActorID: in.UserID, Action: "identity.username.changed", TargetID: in.UserID})
	})
	if err != nil {
		return User{}, err
	}
	return result, nil
}
func (s *Service) Login(ctx context.Context, cmd LoginCommand) (authenticationResult AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "Login")
	defer func() { finish(retErr) }()
	identifier := strings.TrimSpace(cmd.Identifier)
	var (
		a   domain.Account
		err error
	)
	if strings.Contains(identifier, "@") {
		var email string
		if email, err = domain.NormalizeEmail(identifier); err != nil {
			return AuthenticationResult{}, domain.ErrInvalidCredentials
		}
		a, err = s.deps.Accounts.AccountByEmail(ctx, email)
	} else {
		var username string
		if username, err = domain.NormalizeUsername(identifier); err != nil {
			return AuthenticationResult{}, domain.ErrInvalidCredentials
		}
		a, err = s.deps.Accounts.AccountByUsername(ctx, username)
	}
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return AuthenticationResult{}, dependencyError("lookup login", err)
	}
	valid, err := s.checkPassword(ctx, cmd.Source, a, identifier, cmd.Password)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if !valid || !a.CanAuthenticate() {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	seed, err := prepareSession()
	if err != nil {
		return AuthenticationResult{}, err
	}
	return s.loginSession(ctx, a, seed, cmd.PreviousCookie)
}

// loginSession keeps browser session replacement in the application transaction.
// loginSession 将浏览器会话替换保留在应用事务内。
func (s *Service) loginSession(ctx context.Context, a domain.Account, seed sessionSeed, cookie string) (AuthenticationResult, error) {
	previous, err := s.previousSession(ctx, cookie)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if previous.Snapshot().ID == "" {
		return s.withSession(ctx, a, seed, "", nil)
	}
	return s.replaceLoginSession(ctx, a, previous, seed)
}

// replaceLoginSession locks both accounts in ID order and commits replacement atomically.
// replaceLoginSession 按 ID 顺序锁定两个账号，并原子提交登录会话替换。
func (s *Service) replaceLoginSession(ctx context.Context, expected domain.Account, previous domain.Session, seed sessionSeed) (AuthenticationResult, error) {
	var result AuthenticationResult
	err := s.deps.Work.Within(ctx, func(tx Transaction) error {
		ids := []string{string(expected.Snapshot().ID)}
		if previous.Snapshot().UserID != expected.Snapshot().ID {
			ids = append(ids, string(previous.Snapshot().UserID))
		}
		sort.Strings(ids)
		accounts := make(map[domain.AccountID]domain.Account, len(ids))
		for _, id := range ids {
			a, err := tx.Accounts.Account(ctx, id, true)
			if err != nil {
				return err
			}
			accounts[a.Snapshot().ID] = a
		}
		a := accounts[expected.Snapshot().ID]
		v, x := a.Snapshot(), expected.Snapshot()
		if !a.CanAuthenticate() || v.SecurityVersion != x.SecurityVersion || v.PasswordHash != x.PasswordHash {
			return domain.ErrInvalidCredentials
		}
		if err := s.revokeCurrentSession(ctx, tx, accounts[previous.Snapshot().UserID], previous, seed.now); err != nil {
			return err
		}
		var issueErr error
		result, issueErr = s.issue(ctx, tx, a, seed, "")
		return issueErr
	})
	if err != nil {
		return AuthenticationResult{}, dependencyError("replace login session", err)
	}
	return result, nil
}
func (s *Service) withSession(ctx context.Context, expected domain.Account, seed sessionSeed, oldID string, change func(*domain.Account) error) (AuthenticationResult, error) {
	var result AuthenticationResult
	err := s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, string(expected.Snapshot().ID), true)
		if err != nil {
			return err
		}
		v, x := a.Snapshot(), expected.Snapshot()
		if v.SecurityVersion != x.SecurityVersion || v.PasswordHash != x.PasswordHash || v.GitHubSubject != x.GitHubSubject || !a.CanAuthenticate() {
			return domain.ErrInvalidCredentials
		}
		if oldID != "" {
			old, err := tx.Sessions.Session(ctx, oldID, true)
			if err != nil {
				return err
			}
			if !old.IsCurrentFor(a, seed.now, s.idleTTL) {
				return domain.ErrInvalidToken
			}
		}
		if change != nil {
			if err := change(&a); err != nil {
				return err
			}
			if err := tx.Accounts.SaveAccount(ctx, a); err != nil {
				return err
			}
			if v.PasswordHash != a.Snapshot().PasswordHash {
				if err := tx.Tokens.InvalidateTokens(ctx, string(v.ID), domain.PasswordReset, seed.now); err != nil {
					return err
				}
			}
		}
		result, err = s.issue(ctx, tx, a, seed, oldID)
		return err
	})
	if err != nil {
		return AuthenticationResult{}, dependencyError("establish session", err)
	}
	return result, nil
}
func (s *Service) ChangePassword(ctx context.Context, cmd ChangePasswordCommand) (authenticationResult AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "ChangePassword")
	defer func() { finish(retErr) }()
	if !domain.ValidID(cmd.UserID) {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	if err := domain.ValidatePassword(cmd.NewPassword); err != nil {
		return AuthenticationResult{}, err
	}
	a, err := s.deps.Accounts.Account(ctx, cmd.UserID, false)
	if err != nil {
		return AuthenticationResult{}, dependencyError("load credential", err)
	}
	valid, err := s.checkPassword(ctx, cmd.Source, a, cmd.UserID, cmd.CurrentPassword)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if !valid {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	hash, err := s.deps.Passwords.Hash(ctx, cmd.NewPassword)
	if err != nil {
		return AuthenticationResult{}, err
	}
	seed, err := prepareSession()
	if err != nil {
		return AuthenticationResult{}, err
	}
	v := a.Snapshot()
	return s.withSession(ctx, a, seed, "", func(locked *domain.Account) error {
		return locked.ChangePassword(v.SecurityVersion, v.PasswordHash, hash)
	})
}
func (s *Service) Reauthenticate(ctx context.Context, in ReauthenticateCommand) (authenticationResult AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "Reauthenticate")
	defer func() { finish(retErr) }()
	userID, sessionID, password := in.UserID, in.SessionID, in.Password
	if !domain.ValidID(userID) || !domain.ValidID(sessionID) {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	a, err := s.deps.Accounts.Account(ctx, userID, false)
	if err != nil {
		return AuthenticationResult{}, dependencyError("load reauthentication account", err)
	}
	ok, err := s.checkPassword(ctx, in.Source, a, userID, password)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if !ok {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	seed, err := prepareSession()
	if err != nil {
		return AuthenticationResult{}, err
	}
	return s.withSession(ctx, a, seed, sessionID, nil)
}
func (s *Service) Authenticate(ctx context.Context, cookie string) (returnedUser User, returnedSession Session, retErr error) {
	ctx, finish := s.startTrace(ctx, "Authenticate")
	defer func() { finish(retErr) }()
	return s.authenticate(ctx, cookie, true)
}

// InspectSession checks current credentials without extending the idle lifetime of a stream.
// InspectSession 校验当前凭据，不因长连接延长闲置期限。
func (s *Service) InspectSession(ctx context.Context, cookie string) (User, Session, error) {
	return s.authenticate(ctx, cookie, false)
}
func (s *Service) authenticate(ctx context.Context, cookie string, renew bool) (User, Session, error) {
	if len(cookie) != secretLength || strings.Contains(cookie, ".") {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	session, err := s.deps.Sessions.SessionByDigest(ctx, digest(cookie))
	if err != nil {
		return User{}, Session{}, tokenError(err)
	}
	a, err := s.deps.Accounts.Account(ctx, string(session.Snapshot().UserID), false)
	if err != nil {
		return User{}, Session{}, tokenError(err)
	}
	now := time.Now().UTC()
	if !session.IsCurrentFor(a, now, s.idleTTL) {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	if renew && now.Sub(time.Unix(session.Snapshot().LastSeenAt, 0)) >= sessionRenewInterval {
		err = s.deps.Work.Within(ctx, func(tx Transaction) error {
			locked, err := tx.Accounts.Account(ctx, string(a.Snapshot().ID), true)
			if err != nil {
				return err
			}
			current, err := tx.Sessions.Session(ctx, string(session.Snapshot().ID), true)
			if err != nil {
				return err
			}
			if !current.IsCurrentFor(locked, now, s.idleTTL) {
				return domain.ErrInvalidToken
			}
			if err := current.Renew(now); err != nil {
				return err
			}
			if err := tx.Sessions.SaveSession(ctx, current); err != nil {
				return err
			}
			a, session = locked, current
			return nil
		})
		if err != nil {
			return User{}, Session{}, dependencyError("renew session", err)
		}
	}
	return userResult(a), sessionResult(session), nil
}
func (s *Service) VerifyCSRF(session Session, token string) bool {
	return len(token) == secretLength && len(session.CSRFHash) == 64 && subtle.ConstantTimeCompare([]byte(session.CSRFHash), []byte(digest(token))) == 1
}
func (s *Service) IssueAnonymousCSRF() (string, error) { return randomSecret() }
func (s *Service) RotateCSRF(ctx context.Context, result Session) (token string, retErr error) {
	ctx, finish := s.startTrace(ctx, "RotateCSRF")
	defer func() { finish(retErr) }()
	raw, err := randomSecret()
	if err != nil {
		return "", err
	}
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, result.UserID, true)
		if err != nil {
			return err
		}
		v, err := tx.Sessions.Session(ctx, result.ID, true)
		if err != nil {
			return err
		}
		if !v.IsCurrentFor(a, time.Now().UTC(), s.idleTTL) {
			return domain.ErrInvalidToken
		}
		if err := v.RotateCSRF(domain.Digest(digest(raw))); err != nil {
			return err
		}
		return tx.Sessions.SaveSession(ctx, v)
	})
	if err != nil {
		return "", dependencyError("rotate CSRF", err)
	}
	return raw, nil
}
func (s *Service) Logout(ctx context.Context, in RevokeSessionCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Logout")
	defer func() { finish(retErr) }()
	userID, sessionID := in.UserID, in.SessionID
	if !domain.ValidID(userID) || !domain.ValidID(sessionID) {
		return domain.ErrInvalidToken
	}
	return dependencyError("revoke session", s.deps.Work.Within(ctx, func(tx Transaction) error {
		if _, err := tx.Accounts.Account(ctx, userID, true); err != nil {
			return err
		}
		v, err := tx.Sessions.Session(ctx, sessionID, true)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if string(v.Snapshot().UserID) != userID {
			return domain.ErrInvalidToken
		}
		v.Revoke(time.Now().UTC())
		return tx.Sessions.SaveSession(ctx, v)
	}))
}
func (s *Service) LogoutAll(ctx context.Context, userID string) (retErr error) {
	ctx, finish := s.startTrace(ctx, "LogoutAll")
	defer func() { finish(retErr) }()
	return dependencyError("revoke sessions", s.deps.Work.Within(ctx, func(tx Transaction) error {
		if _, err := tx.Accounts.Account(ctx, userID, true); err != nil {
			return err
		}
		now := time.Now().UTC()
		items, err := tx.Sessions.ActiveSessions(ctx, userID, now, s.idleTTL)
		if err != nil {
			return err
		}
		for _, v := range items {
			v.Revoke(now)
			if err := tx.Sessions.SaveSession(ctx, v); err != nil {
				return err
			}
		}
		return nil
	}))
}
func (s *Service) Sessions(ctx context.Context, userID string) (sessions []Session, retErr error) {
	ctx, finish := s.startTrace(ctx, "Sessions")
	defer func() { finish(retErr) }()
	items, err := s.deps.Sessions.ActiveSessions(ctx, userID, time.Now().UTC(), s.idleTTL)
	if err != nil {
		return nil, dependencyError("list sessions", err)
	}
	out := make([]Session, 0, len(items))
	for _, v := range items {
		out = append(out, sessionResult(v))
	}
	if s.deps.Security != nil && len(out) > 0 {
		ids := []string{}
		for _, r := range out {
			ids = append(ids, r.ID)
		}
		events, e := s.deps.Security.SessionEvents(ctx, ids)
		if e != nil {
			return nil, e
		}
		for i, r := range out {
			for _, ev := range events {
				if ev.SessionID == r.ID {
					out[i].IP = MaskedIP(ev.IP)
					out[i].Device = ev.Device
					break
				}
			}
		}
	}
	return out, nil
}
func (s *Service) Me(ctx context.Context, id string) (returnedUser User, retErr error) {
	ctx, finish := s.startTrace(ctx, "Me")
	defer func() { finish(retErr) }()
	a, err := s.deps.Accounts.Account(ctx, id, false)
	if err != nil {
		return User{}, dependencyError("load account", err)
	}
	return userResult(a), nil
}
func (s *Service) BeginGitHub(ctx context.Context, in BeginGitHubCommand) (authorizationURL string, browserToken string, retErr error) {
	ctx, finish := s.startTrace(ctx, "BeginGitHub")
	defer func() { finish(retErr) }()
	intent, userID, sessionID, authTime := in.Intent, in.UserID, in.SessionID, in.AuthTime
	if s.deps.GitHub == nil {
		return "", "", domain.ErrGitHubUnavailable
	}
	if intent != OAuthLogin && intent != OAuthLink && intent != OAuthReauthenticate {
		return "", "", domain.ErrInvalidToken
	}
	if intent != OAuthLogin && (userID == "" || sessionID == "") {
		return "", "", domain.ErrInvalidToken
	}
	if intent == OAuthLink && !recentAuthentication(authTime, time.Now().UTC()) {
		return "", "", domain.ErrReauthenticationRequired
	}
	state, err := randomSecret()
	if err != nil {
		return "", "", err
	}
	verifier, err := randomSecret()
	if err != nil {
		return "", "", err
	}
	browser, err := randomSecret()
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	flow := OAuthFlow{Provider: s.provider, Version: s.providerVersion, Intent: intent, UserID: userID, SessionID: sessionID, Verifier: verifier, BrowserHash: digest(browser), ExpiresAt: time.Now().UTC().Add(OAuthFlowTTL).Unix()}
	if err := s.deps.Flows.SaveOAuthFlow(ctx, digest(state), flow); err != nil {
		return "", "", dependencyError("save GitHub authorization flow", err)
	}
	url, err := s.deps.GitHub.AuthorizationURL(state, challenge)
	if err != nil {
		return "", "", domain.ErrGitHubUnavailable
	}
	return url, browser, nil
}

func (s *Service) CompleteGitHub(ctx context.Context, in CompleteGitHubCommand) (authenticationResult AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "CompleteGitHub")
	defer func() { finish(retErr) }()
	flow, err := s.consumeGitHubFlow(ctx, in)
	if err != nil {
		return AuthenticationResult{}, err
	}
	profile, err := s.exchangeGitHubProfile(ctx, in, flow)
	if err != nil {
		return AuthenticationResult{}, err
	}
	seed, err := prepareSession()
	if err != nil {
		return AuthenticationResult{}, err
	}
	if flow.Intent != OAuthLogin {
		return s.completeBoundGitHub(ctx, in, flow, profile, seed)
	}
	return s.completeGitHubLogin(ctx, in, profile, seed)
}

// consumeGitHubFlow validates and consumes the browser-bound authorization once.
// consumeGitHubFlow 校验并单次消费绑定浏览器的授权流程。
func (s *Service) consumeGitHubFlow(ctx context.Context, in CompleteGitHubCommand) (OAuthFlow, error) {
	code, state, browser := in.Code, in.State, in.Browser
	if s.deps.GitHub == nil {
		return OAuthFlow{}, domain.ErrGitHubUnavailable
	}
	if code == "" || len(code) > maxOAuthCodeLength || len(state) != secretLength || len(browser) != secretLength {
		return OAuthFlow{}, domain.ErrInvalidToken
	}
	flow, err := s.deps.Flows.ConsumeOAuthFlow(ctx, digest(state))
	if err != nil {
		return OAuthFlow{}, dependencyError("consume OAuth flow", err)
	}
	if flow.Provider != s.provider || flow.Version != s.providerVersion || flow.ExpiresAt <= time.Now().Unix() || subtle.ConstantTimeCompare([]byte(flow.BrowserHash), []byte(digest(browser))) != 1 || (flow.Intent != OAuthLogin && flow.Intent != OAuthLink && flow.Intent != OAuthReauthenticate) {
		return OAuthFlow{}, domain.ErrInvalidToken
	}
	return flow, nil
}

func (s *Service) exchangeGitHubProfile(ctx context.Context, in CompleteGitHubCommand, flow OAuthFlow) (GitHubProfile, error) {
	p, err := s.deps.GitHub.Exchange(ctx, in.Code, flow.Verifier, oauthScope)
	if err != nil {
		return GitHubProfile{}, dependencyError("exchange GitHub profile", err)
	}
	if p.Subject == "" {
		return GitHubProfile{}, domain.ErrGitHubEmailMissing
	}
	if p.EmailVerified {
		p.Email, err = domain.NormalizeEmail(p.Email)
		if err != nil {
			p.EmailVerified = false
			p.Email = ""
		}
	} else {
		p.Email = ""
	}
	return p, nil
}

func (s *Service) completeBoundGitHub(ctx context.Context, in CompleteGitHubCommand, flow OAuthFlow, p GitHubProfile, seed sessionSeed) (AuthenticationResult, error) {
	u, current, err := s.Authenticate(ctx, in.Cookie)
	if err != nil {
		return AuthenticationResult{}, tokenError(err)
	}
	if u.ID != flow.UserID || current.ID != flow.SessionID {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	a, err := s.deps.Accounts.Account(ctx, u.ID, false)
	if err != nil {
		return AuthenticationResult{}, err
	}
	if flow.Intent == OAuthLink {
		if !recentAuthentication(current.AuthTime, time.Now()) {
			return AuthenticationResult{}, domain.ErrReauthenticationRequired
		}
		return s.withSession(ctx, a, seed, current.ID, func(v *domain.Account) error {
			return v.BindExternal(domain.ExternalCredential(s.platform(), p.Subject, p.Email))
		})
	}
	if a.Snapshot().Subject(s.platform()) != p.Subject {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	return s.withSession(ctx, a, seed, current.ID, nil)
}

func (s *Service) completeGitHubLogin(ctx context.Context, in CompleteGitHubCommand, p GitHubProfile, seed sessionSeed) (AuthenticationResult, error) {
	a, err := s.deps.Accounts.AccountByExternal(ctx, s.platform(), p.Subject)
	if err == nil {
		return s.loginSession(ctx, a, seed, in.Cookie)
	}
	if !errors.Is(err, domain.ErrNotFound) {
		return AuthenticationResult{}, dependencyError("lookup external account", err)
	}
	if s.provider != "" {
		open, e := s.deps.Access.RegistrationOpen(ctx)
		if e != nil || !open {
			return AuthenticationResult{}, ErrConflict
		}
	} else if !p.EmailVerified {
		return AuthenticationResult{}, domain.ErrGitHubEmailMissing
	}
	return s.registerGitHubAccount(ctx, p, seed, in)
}

// registerGitHubAccount commits account creation and prior-session replacement together.
// registerGitHubAccount 将账号创建与旧会话替换一同提交。
func (s *Service) registerGitHubAccount(ctx context.Context, p GitHubProfile, seed sessionSeed, in CompleteGitHubCommand) (AuthenticationResult, error) {
	id, err := security.NewID()
	if err != nil {
		return AuthenticationResult{}, err
	}
	name := strings.TrimSpace(p.Name)
	if domain.ValidateDisplayName(name) != nil {
		name = p.Email
	}
	var a domain.Account
	if s.provider == "" {
		a, err = domain.NewAccount(domain.AccountID(id), domain.Email(p.Email), "", name, "", p.Subject, p.Email, false, seed.now)
	} else {
		username := "reader-" + strings.ReplaceAll(id, "-", "")[:14]
		name = strings.TrimSpace(p.Name)
		if domain.ValidateDisplayName(name) != nil || len([]rune(name)) > 32 {
			name = username
		}
		v := domain.AccountState{ID: domain.AccountID(id), Username: username, DisplayName: name, ReaderRegistration: true, Status: domain.AccountActive, SecurityVersion: 1}
		if p.Email != "" {
			n := seed.now.Unix()
			v.VerifiedAt = &n
			v.Email = domain.Email(p.Email)
		}
		if s.provider == "github" {
			v.GitHubSubject = p.Subject
			v.GitHubEmail = p.Email
		} else {
			v.Others[0] = domain.ExternalCredential(s.provider, p.Subject, p.Email)
		}
		a, err = domain.RestoreAccount(v)
	}
	if err != nil {
		return AuthenticationResult{}, err
	}
	previous, err := s.previousSession(ctx, in.Cookie)
	if err != nil {
		return AuthenticationResult{}, err
	}
	var result AuthenticationResult
	err = s.deps.Work.Within(ctx, func(tx Transaction) error {
		var previousAccount domain.Account
		if previous.Snapshot().ID != "" {
			var err error
			previousAccount, err = tx.Accounts.Account(ctx, string(previous.Snapshot().UserID), true)
			if err != nil {
				return err
			}
		}
		if p.Email != "" {
			if err := tx.Accounts.LockEmail(ctx, p.Email); err != nil {
				return err
			}
			if _, err := tx.Accounts.AccountByEmail(ctx, p.Email); err == nil {
				return domain.ErrAccountLinkRequired
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		if err := tx.Accounts.InsertAccount(ctx, a); err != nil {
			return err
		}
		if previous.Snapshot().ID != "" {
			if err := s.revokeCurrentSession(ctx, tx, previousAccount, previous, seed.now); err != nil {
				return err
			}
		}
		result, err = s.issue(ctx, tx, a, seed, "")
		return err
	})
	if err != nil {
		return AuthenticationResult{}, dependencyError("register external account", err)
	}
	return result, nil
}
func (s *Service) UnlinkGitHub(ctx context.Context, in UnlinkGitHubCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "UnlinkGitHub")
	defer func() { finish(retErr) }()
	id, authTime := in.UserID, in.AuthTime
	if !recentAuthentication(authTime, time.Now()) {
		return domain.ErrReauthenticationRequired
	}
	return dependencyError("unlink external identity", s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, id, true)
		if err != nil {
			return err
		}
		if err := a.UnbindGitHub(); err != nil {
			return err
		}
		return tx.Accounts.SaveAccount(ctx, a)
	}))
}
func recentAuthentication(authTime int64, now time.Time) bool {
	at := time.Unix(authTime, 0)
	return authTime > 0 && !at.After(now) && now.Sub(at) <= recentAuthWindow
}

func EncodeFlow(v OAuthFlow) (string, error) { b, err := json.Marshal(v); return string(b), err }
func DecodeFlow(v string) (OAuthFlow, error) {
	var f OAuthFlow
	err := json.Unmarshal([]byte(v), &f)
	return f, err
}
func digest(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// dependencyError hides infrastructure details while preserving safe domain outcomes.
// dependencyError 隐藏基础设施错误细节，同时保留可安全映射的领域结果。
func dependencyError(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	for _, safe := range []error{
		domain.ErrInvalidToken,
		domain.ErrInvalidCredentials,
		domain.ErrInvalidEmail,
		domain.ErrInvalidPassword,
		domain.ErrInvalidDisplayName,
		domain.ErrCommonPassword,
		domain.ErrConflict,
		domain.ErrNotFound,
		domain.ErrAccountLinkRequired,
		domain.ErrUnavailable,
		domain.ErrGitHubUnavailable,
		domain.ErrGitHubEmailMissing,
		domain.ErrReauthenticationRequired,
	} {
		if errors.Is(err, safe) {
			return err
		}
	}
	return fmt.Errorf("%w: %s", domain.ErrUnavailable, operation)
}

func randomSecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// startTrace keeps instrumentation optional for isolated application tests.
// startTrace 使独立应用测试可不装配观测实现。
func (s *Service) startTrace(ctx context.Context, op string) (context.Context, func(error)) {
	if s.deps.Tracer == nil {
		return ctx, func(error) {}
	}
	return s.deps.Tracer.Start(ctx, op)
}

// previousSession resolves an optional cookie; only absence is ignored.
// previousSession 解析可选 Cookie，仅忽略会话不存在。
func (s *Service) previousSession(ctx context.Context, cookie string) (domain.Session, error) {
	if len(cookie) != secretLength {
		return domain.Session{}, nil
	}
	previous, err := s.deps.Sessions.SessionByDigest(ctx, digest(cookie))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.Session{}, nil
	}
	return previous, dependencyError("lookup prior session", err)
}

// revokeCurrentSession reloads and revokes a live prior session while its account is locked.
// revokeCurrentSession 在账号已锁定时重新加载并撤销有效的旧会话。
func (s *Service) revokeCurrentSession(ctx context.Context, tx Transaction, account domain.Account, previous domain.Session, now time.Time) error {
	current, err := tx.Sessions.Session(ctx, string(previous.Snapshot().ID), true)
	if err != nil {
		return err
	}
	if !current.IsCurrentFor(account, now, s.idleTTL) {
		return nil
	}
	current.Revoke(now)
	return tx.Sessions.SaveSession(ctx, current)
}

// RegisterReader does not provision any organization membership.
// RegisterReader 不为读者创建组织成员关系。
func (s *Service) RegisterReader(ctx context.Context, username, email, password string) error {
	initialized, err := s.deps.Accounts.HasAccounts(ctx)
	if err != nil || !initialized {
		return ErrUnavailable
	}
	address, err := domain.NewEmail(email)
	if err != nil {
		return err
	}
	if _, err = domain.ValidateChosenUsername(username); err != nil {
		return err
	}
	if err = domain.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.deps.Passwords.Hash(ctx, password)
	if err != nil {
		return err
	}
	id, err := security.NewID()
	if err != nil {
		return err
	}
	a, err := domain.NewReader(domain.AccountID(id), address, username, hash)
	if err != nil {
		return err
	}
	return s.deps.Work.Within(ctx, func(tx Transaction) error {
		if err := tx.Accounts.LockEmail(ctx, string(address)); err != nil {
			return err
		}
		return tx.Accounts.InsertAccount(ctx, a)
	})
}

func (s *Service) Rename(ctx context.Context, userID, name string) error {
	return s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, err := tx.Accounts.Account(ctx, userID, true)
		if err != nil {
			return err
		}
		if err = a.Rename(name); err != nil {
			return err
		}
		return tx.Accounts.SaveAccount(ctx, a)
	})
}
