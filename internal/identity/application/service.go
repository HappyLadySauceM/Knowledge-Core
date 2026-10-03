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

type Service struct {
	deps            Dependencies
	webURL          string
	idleTTL, maxTTL time.Duration
}

// New creates a service whose writes are coordinated by an explicit unit of work.
// New 创建由显式工作单元协调写入的服务。
func New(deps Dependencies, webURL string, idle, max time.Duration) (*Service, error) {
	if deps.Accounts == nil || deps.Sessions == nil || deps.Tokens == nil || deps.Flows == nil || deps.Work == nil || deps.Passwords == nil || deps.EmailPreparer == nil || idle <= 0 || max < idle {
		return nil, errors.New("invalid identity dependencies")
	}
	return &Service{deps: deps, webURL: strings.TrimRight(webURL, "/"), idleTTL: idle, maxTTL: max}, nil
}
func userResult(a domain.Account) User {
	v := a.Snapshot()
	return User{ID: string(v.ID), Email: string(v.Email), DisplayName: v.DisplayName, Status: string(v.Status), EmailVerifiedAt: v.VerifiedAt, SecurityVersion: v.SecurityVersion}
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
	id, e := security.NewID()
	if e != nil {
		return sessionSeed{}, e
	}
	raw, e := randomSecret()
	if e != nil {
		return sessionSeed{}, e
	}
	csrf, e := randomSecret()
	return sessionSeed{id: id, raw: raw, csrf: csrf, now: time.Now().UTC()}, e
}

// issue applies admission and replacement inside the caller's transaction.
// issue 在调用方事务中执行会话准入和替换。
func (s *Service) issue(ctx context.Context, tx Transaction, a domain.Account, seed sessionSeed, oldID string) (AuthenticationResult, error) {
	if !a.CanAuthenticate() {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	if oldID != "" {
		old, e := tx.Sessions.Session(ctx, oldID, true)
		if e != nil {
			return AuthenticationResult{}, e
		}
		if old.Snapshot().UserID != a.Snapshot().ID {
			return AuthenticationResult{}, domain.ErrInvalidToken
		}
		old.Revoke(seed.now)
		if e := tx.Sessions.SaveSession(ctx, old); e != nil {
			return AuthenticationResult{}, e
		}
	}
	current, e := tx.Sessions.ActiveSessions(ctx, string(a.Snapshot().ID), seed.now, s.idleTTL)
	if e != nil {
		return AuthenticationResult{}, e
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
		if e := tx.Sessions.SaveSession(ctx, v); e != nil {
			return AuthenticationResult{}, e
		}
	}
	v := a.Snapshot()
	session, e := domain.NewSession(domain.SessionState{ID: domain.SessionID(seed.id), UserID: v.ID, TokenHash: domain.Digest(digest(seed.raw)), CSRFHash: domain.Digest(digest(seed.csrf)), SecurityVersion: v.SecurityVersion, AuthTime: seed.now.Unix(), LastSeenAt: seed.now.Unix(), CreatedAt: seed.now.Unix(), ExpiresAt: seed.now.Add(s.maxTTL).Unix()}, seed.now)
	if e != nil {
		return AuthenticationResult{}, e
	}
	if e := tx.Sessions.InsertSession(ctx, session); e != nil {
		return AuthenticationResult{}, e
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
	normalized, e := domain.NewEmail(email)
	if e != nil {
		if purpose == domain.PasswordReset {
			return nil
		}
		return e
	}
	var account domain.Account
	a, e := s.deps.Accounts.AccountByEmail(ctx, string(normalized))
	if e != nil && !errors.Is(e, domain.ErrNotFound) {
		return dependencyError("lookup account", e)
	}
	if purpose == domain.EmailVerification && e == nil {
		return nil
	}
	if purpose == domain.PasswordReset {
		if e != nil || !a.CanAuthenticate() {
			return nil
		}
		account = a
	}
	raw, e := randomSecret()
	if e != nil {
		return e
	}
	id, e := security.NewID()
	if e != nil {
		return e
	}
	now := time.Now().UTC()
	expiry := now.Add(24 * time.Hour)
	template := notification.TemplateEmailVerification
	path := "/verify-email"
	if purpose == domain.PasswordReset {
		expiry = now.Add(30 * time.Minute)
		template = notification.TemplatePasswordReset
		path = "/reset-password"
	}
	mail, e := s.deps.EmailPreparer.Prepare(ctx, notification.EmailCommand{Template: template, Recipient: string(normalized), Variables: map[string]string{"action_url": s.webURL + path + "?token=" + url.QueryEscape(raw)}, AvailableAt: now, ExpiresAt: expiry})
	if e != nil {
		return dependencyError("prepare email", e)
	}
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if purpose == domain.PasswordReset {
			locked, e := tx.Accounts.Account(ctx, string(account.Snapshot().ID), true)
			if e != nil {
				return e
			}
			if !locked.CanAuthenticate() {
				return nil
			}
			account = locked
		} else {
			if e := tx.Accounts.LockEmail(ctx, string(normalized)); e != nil {
				return e
			}
			if _, e := tx.Accounts.AccountByEmail(ctx, string(normalized)); e == nil {
				return nil
			} else if !errors.Is(e, domain.ErrNotFound) {
				return e
			}
		}
		if purpose == domain.PasswordReset {
			if e := tx.Tokens.InvalidateTokens(ctx, string(normalized), purpose, now); e != nil {
				return e
			}
		}
		token, e := domain.NewToken(domain.TokenState{ID: domain.TokenID(id), UserID: account.Snapshot().ID, Email: normalized, Purpose: purpose, Hash: domain.Digest(digest(raw)), ExpiresAt: expiry.Unix()}, now)
		if e != nil {
			return e
		}
		if e := tx.Tokens.InsertToken(ctx, token); e != nil {
			return e
		}
		return tx.Emails.Enqueue(ctx, mail)
	})
	return dependencyError("queue operation email", e)
}
func (s *Service) ConfirmRegistration(ctx context.Context, in ConfirmRegistrationCommand) (ret0 User, retErr error) {
	ctx, finish := s.startTrace(ctx, "ConfirmRegistration")
	defer func() { finish(retErr) }()
	token, password, name := in.Token, in.Password, in.DisplayName
	if token == "" || len(token) > 128 {
		return User{}, domain.ErrInvalidToken
	}
	if e := domain.ValidatePassword(password); e != nil {
		return User{}, e
	}
	name = strings.TrimSpace(name)
	if e := domain.ValidateDisplayName(name); e != nil {
		return User{}, e
	}
	hash, e := s.deps.Passwords.Hash(ctx, password)
	if e != nil {
		return User{}, e
	}
	id, e := security.NewID()
	if e != nil {
		return User{}, e
	}
	lookup, e := s.deps.Tokens.Token(ctx, digest(token), false)
	if e != nil {
		return User{}, tokenError(e)
	}
	var result User
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		if e := tx.Accounts.LockEmail(ctx, string(lookup.Snapshot().Email)); e != nil {
			return e
		}
		t, e := tx.Tokens.Token(ctx, digest(token), true)
		if e != nil {
			return tokenError(e)
		}
		now := time.Now().UTC()
		if e := t.Consume(domain.EmailVerification, now); e != nil {
			return e
		}
		a, e := domain.NewAccount(domain.AccountID(id), t.Snapshot().Email, name, hash, "", "", now)
		if e != nil {
			return e
		}
		if e := tx.Accounts.InsertAccount(ctx, a); e != nil {
			return e
		}
		if e := tx.Tokens.SaveToken(ctx, t); e != nil {
			return e
		}
		if e := tx.Tokens.InvalidateTokens(ctx, string(t.Snapshot().Email), domain.EmailVerification, now); e != nil {
			return e
		}
		result = userResult(a)
		return nil
	})
	if e != nil {
		return User{}, dependencyError("confirm registration", e)
	}
	return result, nil
}
func tokenError(e error) error {
	if errors.Is(e, domain.ErrNotFound) {
		return domain.ErrInvalidToken
	}
	return dependencyError("token lookup", e)
}
func (s *Service) ResetPassword(ctx context.Context, in ResetPasswordCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "ResetPassword")
	defer func() { finish(retErr) }()
	token, password := in.Token, in.Password
	if token == "" || len(token) > 128 {
		return domain.ErrInvalidToken
	}
	if e := domain.ValidatePassword(password); e != nil {
		return e
	}
	hash, e := s.deps.Passwords.Hash(ctx, password)
	if e != nil {
		return e
	}
	lookup, e := s.deps.Tokens.Token(ctx, digest(token), false)
	if e != nil {
		return tokenError(e)
	}
	v := lookup.Snapshot()
	if v.Purpose != domain.PasswordReset {
		return domain.ErrInvalidToken
	}
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, e := tx.Accounts.Account(ctx, string(v.UserID), true)
		if e != nil {
			return tokenError(e)
		}
		t, e := tx.Tokens.Token(ctx, digest(token), true)
		if e != nil {
			return tokenError(e)
		}
		now := time.Now().UTC()
		if e := t.Consume(domain.PasswordReset, now); e != nil {
			return e
		}
		if e := a.ResetPassword(hash); e != nil {
			return e
		}
		if e := tx.Accounts.SaveAccount(ctx, a); e != nil {
			return e
		}
		if e := tx.Tokens.SaveToken(ctx, t); e != nil {
			return e
		}
		return tx.Tokens.InvalidateTokens(ctx, string(v.Email), domain.PasswordReset, now)
	})
	return dependencyError("reset password", e)
}
func (s *Service) Login(ctx context.Context, cmd LoginCommand) (ret0 AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "Login")
	defer func() { finish(retErr) }()
	email, e := domain.NormalizeEmail(cmd.Email)
	if e != nil {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	a, e := s.deps.Accounts.AccountByEmail(ctx, email)
	if e != nil && !errors.Is(e, domain.ErrNotFound) {
		return AuthenticationResult{}, dependencyError("lookup login", e)
	}
	valid, e := s.deps.Passwords.Verify(ctx, a.Snapshot().PasswordHash, cmd.Password)
	if e != nil {
		return AuthenticationResult{}, e
	}
	if !valid || !a.CanAuthenticate() {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	return s.loginSession(ctx, a, seed, cmd.PreviousCookie)
}

// loginSession keeps browser session replacement in the application transaction.
// loginSession 将浏览器会话替换保留在应用事务内。
func (s *Service) loginSession(ctx context.Context, a domain.Account, seed sessionSeed, cookie string) (AuthenticationResult, error) {
	var previous domain.Session
	if len(cookie) == 43 {
		old, e := s.deps.Sessions.SessionByDigest(ctx, digest(cookie))
		if e == nil {
			previous = old
		} else if e != nil && !errors.Is(e, domain.ErrNotFound) {
			return AuthenticationResult{}, e
		}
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
			a, e := tx.Accounts.Account(ctx, id, true)
			if e != nil {
				return e
			}
			accounts[a.Snapshot().ID] = a
		}
		a := accounts[expected.Snapshot().ID]
		v, x := a.Snapshot(), expected.Snapshot()
		if !a.CanAuthenticate() || v.SecurityVersion != x.SecurityVersion || v.PasswordHash != x.PasswordHash {
			return domain.ErrInvalidCredentials
		}
		old, e := tx.Sessions.Session(ctx, string(previous.Snapshot().ID), true)
		if e != nil {
			return e
		}
		if old.IsCurrentFor(accounts[previous.Snapshot().UserID], seed.now, s.idleTTL) {
			old.Revoke(seed.now)
			if e := tx.Sessions.SaveSession(ctx, old); e != nil {
				return e
			}
		}
		result, e = s.issue(ctx, tx, a, seed, "")
		return e
	})
	if err != nil {
		return AuthenticationResult{}, dependencyError("replace login session", err)
	}
	return result, nil
}
func (s *Service) withSession(ctx context.Context, expected domain.Account, seed sessionSeed, oldID string, change func(*domain.Account) error) (AuthenticationResult, error) {
	var result AuthenticationResult
	e := s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, e := tx.Accounts.Account(ctx, string(expected.Snapshot().ID), true)
		if e != nil {
			return e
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
			if e := change(&a); e != nil {
				return e
			}
			if e := tx.Accounts.SaveAccount(ctx, a); e != nil {
				return e
			}
		}
		result, e = s.issue(ctx, tx, a, seed, oldID)
		return e
	})
	if e != nil {
		return AuthenticationResult{}, dependencyError("establish session", e)
	}
	return result, nil
}
func (s *Service) ChangePassword(ctx context.Context, cmd ChangePasswordCommand) (ret0 AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "ChangePassword")
	defer func() { finish(retErr) }()
	if !domain.ValidID(cmd.UserID) {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	if e := domain.ValidatePassword(cmd.NewPassword); e != nil {
		return AuthenticationResult{}, e
	}
	a, e := s.deps.Accounts.Account(ctx, cmd.UserID, false)
	if e != nil {
		return AuthenticationResult{}, dependencyError("load credential", e)
	}
	valid, e := s.deps.Passwords.Verify(ctx, a.Snapshot().PasswordHash, cmd.CurrentPassword)
	if e != nil {
		return AuthenticationResult{}, e
	}
	if !valid {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	hash, e := s.deps.Passwords.Hash(ctx, cmd.NewPassword)
	if e != nil {
		return AuthenticationResult{}, e
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	v := a.Snapshot()
	return s.withSession(ctx, a, seed, "", func(locked *domain.Account) error {
		return locked.ChangePassword(v.SecurityVersion, v.PasswordHash, hash)
	})
}
func (s *Service) Reauthenticate(ctx context.Context, in ReauthenticateCommand) (ret0 AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "Reauthenticate")
	defer func() { finish(retErr) }()
	userID, sessionID, password := in.UserID, in.SessionID, in.Password
	if !domain.ValidID(userID) || !domain.ValidID(sessionID) {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	a, e := s.deps.Accounts.Account(ctx, userID, false)
	if e != nil {
		return AuthenticationResult{}, dependencyError("load reauthentication account", e)
	}
	ok, e := s.deps.Passwords.Verify(ctx, a.Snapshot().PasswordHash, password)
	if e != nil {
		return AuthenticationResult{}, e
	}
	if !ok {
		return AuthenticationResult{}, domain.ErrInvalidCredentials
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	return s.withSession(ctx, a, seed, sessionID, nil)
}
func (s *Service) Authenticate(ctx context.Context, cookie string) (ret0 User, ret1 Session, retErr error) {
	ctx, finish := s.startTrace(ctx, "Authenticate")
	defer func() { finish(retErr) }()
	if len(cookie) != 43 || strings.Contains(cookie, ".") {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	session, e := s.deps.Sessions.SessionByDigest(ctx, digest(cookie))
	if e != nil {
		return User{}, Session{}, tokenError(e)
	}
	a, e := s.deps.Accounts.Account(ctx, string(session.Snapshot().UserID), false)
	if e != nil {
		return User{}, Session{}, tokenError(e)
	}
	now := time.Now().UTC()
	if !session.IsCurrentFor(a, now, s.idleTTL) {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	if now.Sub(time.Unix(session.Snapshot().LastSeenAt, 0)) >= time.Minute {
		e = s.deps.Work.Within(ctx, func(tx Transaction) error {
			locked, e := tx.Accounts.Account(ctx, string(a.Snapshot().ID), true)
			if e != nil {
				return e
			}
			current, e := tx.Sessions.Session(ctx, string(session.Snapshot().ID), true)
			if e != nil {
				return e
			}
			if !current.IsCurrentFor(locked, now, s.idleTTL) {
				return domain.ErrInvalidToken
			}
			if e := current.Renew(now); e != nil {
				return e
			}
			if e := tx.Sessions.SaveSession(ctx, current); e != nil {
				return e
			}
			a, session = locked, current
			return nil
		})
		if e != nil {
			return User{}, Session{}, dependencyError("renew session", e)
		}
	}
	return userResult(a), sessionResult(session), nil
}
func (s *Service) VerifyCSRF(session Session, token string) bool {
	return len(token) == 43 && len(session.CSRFHash) == 64 && subtle.ConstantTimeCompare([]byte(session.CSRFHash), []byte(digest(token))) == 1
}
func (s *Service) IssueAnonymousCSRF() (string, error) { return randomSecret() }
func (s *Service) RotateCSRF(ctx context.Context, result Session) (ret0 string, retErr error) {
	ctx, finish := s.startTrace(ctx, "RotateCSRF")
	defer func() { finish(retErr) }()
	raw, e := randomSecret()
	if e != nil {
		return "", e
	}
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		a, e := tx.Accounts.Account(ctx, result.UserID, true)
		if e != nil {
			return e
		}
		v, e := tx.Sessions.Session(ctx, result.ID, true)
		if e != nil {
			return e
		}
		if !v.IsCurrentFor(a, time.Now().UTC(), s.idleTTL) {
			return domain.ErrInvalidToken
		}
		if e := v.RotateCSRF(domain.Digest(digest(raw))); e != nil {
			return e
		}
		return tx.Sessions.SaveSession(ctx, v)
	})
	if e != nil {
		return "", dependencyError("rotate CSRF", e)
	}
	return raw, nil
}
func (s *Service) Logout(ctx context.Context, in RevokeSessionCommand) (retErr error) {
	ctx, finish := s.startTrace(ctx, "Logout")
	defer func() { finish(retErr) }()
	userID, sessionID := in.UserID, in.SessionID
	return dependencyError("revoke session", s.deps.Work.Within(ctx, func(tx Transaction) error {
		if _, e := tx.Accounts.Account(ctx, userID, true); e != nil {
			return e
		}
		v, e := tx.Sessions.Session(ctx, sessionID, true)
		if errors.Is(e, domain.ErrNotFound) {
			return nil
		}
		if e != nil {
			return e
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
		if _, e := tx.Accounts.Account(ctx, userID, true); e != nil {
			return e
		}
		now := time.Now().UTC()
		items, e := tx.Sessions.ActiveSessions(ctx, userID, now, s.idleTTL)
		if e != nil {
			return e
		}
		for _, v := range items {
			v.Revoke(now)
			if e := tx.Sessions.SaveSession(ctx, v); e != nil {
				return e
			}
		}
		return nil
	}))
}
func (s *Service) Sessions(ctx context.Context, userID string) (ret0 []Session, retErr error) {
	ctx, finish := s.startTrace(ctx, "Sessions")
	defer func() { finish(retErr) }()
	items, e := s.deps.Sessions.ActiveSessions(ctx, userID, time.Now().UTC(), s.idleTTL)
	if e != nil {
		return nil, dependencyError("list sessions", e)
	}
	out := make([]Session, 0, len(items))
	for _, v := range items {
		out = append(out, sessionResult(v))
	}
	return out, nil
}
func (s *Service) Me(ctx context.Context, id string) (ret0 User, retErr error) {
	ctx, finish := s.startTrace(ctx, "Me")
	defer func() { finish(retErr) }()
	a, e := s.deps.Accounts.Account(ctx, id, false)
	if e != nil {
		return User{}, dependencyError("load account", e)
	}
	return userResult(a), nil
}
func (s *Service) BeginGitHub(ctx context.Context, in BeginGitHubCommand) (ret0 string, ret1 string, retErr error) {
	ctx, finish := s.startTrace(ctx, "BeginGitHub")
	defer func() { finish(retErr) }()
	intent, userID, sessionID, authTime := in.Intent, in.UserID, in.SessionID, in.AuthTime
	if s.deps.GitHub == nil {
		return "", "", domain.ErrGitHubUnavailable
	}
	if intent != "login" && intent != "link" && intent != "reauthenticate" {
		return "", "", domain.ErrInvalidToken
	}
	if intent != "login" && (userID == "" || sessionID == "") {
		return "", "", domain.ErrInvalidToken
	}
	if intent == "link" && !recentAuthentication(authTime, time.Now().UTC()) {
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
	flow := OAuthFlow{Intent: intent, UserID: userID, SessionID: sessionID, Verifier: verifier, BrowserHash: digest(browser), ExpiresAt: time.Now().UTC().Add(10 * time.Minute).Unix()}
	if err := s.deps.Flows.SaveOAuthFlow(ctx, digest(state), flow); err != nil {
		return "", "", dependencyError("save GitHub authorization flow", err)
	}
	url, err := s.deps.GitHub.AuthorizationURL(state, challenge)
	if err != nil {
		return "", "", domain.ErrGitHubUnavailable
	}
	return url, browser, nil
}

func (s *Service) CompleteGitHub(ctx context.Context, in CompleteGitHubCommand) (ret0 AuthenticationResult, retErr error) {
	ctx, finish := s.startTrace(ctx, "CompleteGitHub")
	defer func() { finish(retErr) }()
	code, state, browser, cookie := in.Code, in.State, in.Browser, in.Cookie
	if s.deps.GitHub == nil {
		return AuthenticationResult{}, domain.ErrGitHubUnavailable
	}
	if code == "" || len(code) > 2048 || len(state) != 43 || len(browser) != 43 {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	flow, e := s.deps.Flows.ConsumeOAuthFlow(ctx, digest(state))
	if e != nil {
		return AuthenticationResult{}, dependencyError("consume OAuth flow", e)
	}
	if flow.ExpiresAt <= time.Now().Unix() || subtle.ConstantTimeCompare([]byte(flow.BrowserHash), []byte(digest(browser))) != 1 || (flow.Intent != "login" && flow.Intent != "link" && flow.Intent != "reauthenticate") {
		return AuthenticationResult{}, domain.ErrInvalidToken
	}
	p, e := s.deps.GitHub.Exchange(ctx, code, flow.Verifier, "read:user user:email")
	if e != nil {
		return AuthenticationResult{}, domain.ErrUnavailable
	}
	if p.Subject == "" {
		return AuthenticationResult{}, domain.ErrGitHubEmailMissing
	}
	if p.EmailVerified {
		p.Email, e = domain.NormalizeEmail(p.Email)
		if e != nil {
			p.EmailVerified = false
			p.Email = ""
		}
	} else {
		p.Email = ""
	}
	seed, e := prepareSession()
	if e != nil {
		return AuthenticationResult{}, e
	}
	if flow.Intent != "login" {
		u, current, e := s.Authenticate(ctx, cookie)
		if e != nil || u.ID != flow.UserID || current.ID != flow.SessionID {
			return AuthenticationResult{}, domain.ErrInvalidToken
		}
		a, e := s.deps.Accounts.Account(ctx, u.ID, false)
		if e != nil {
			return AuthenticationResult{}, e
		}
		if flow.Intent == "link" {
			if !recentAuthentication(current.AuthTime, time.Now()) {
				return AuthenticationResult{}, domain.ErrReauthenticationRequired
			}
			return s.withSession(ctx, a, seed, current.ID, func(v *domain.Account) error { return v.BindGitHub(p.Subject, p.Email) })
		}
		if a.Snapshot().GitHubSubject != p.Subject {
			return AuthenticationResult{}, domain.ErrInvalidToken
		}
		return s.withSession(ctx, a, seed, current.ID, nil)
	}
	a, e := s.deps.Accounts.AccountByExternal(ctx, p.Subject)
	if e == nil {
		return s.loginSession(ctx, a, seed, cookie)
	}
	if !errors.Is(e, domain.ErrNotFound) {
		return AuthenticationResult{}, dependencyError("lookup external account", e)
	}
	if !p.EmailVerified {
		return AuthenticationResult{}, domain.ErrGitHubEmailMissing
	}
	id, e := security.NewID()
	if e != nil {
		return AuthenticationResult{}, e
	}
	name := strings.TrimSpace(p.Name)
	if domain.ValidateDisplayName(name) != nil {
		name = p.Email
	}
	a, e = domain.NewAccount(domain.AccountID(id), domain.Email(p.Email), name, "", p.Subject, p.Email, seed.now)
	if e != nil {
		return AuthenticationResult{}, e
	}
	var previous domain.Session
	if len(cookie) == 43 {
		previous, e = s.deps.Sessions.SessionByDigest(ctx, digest(cookie))
		if e != nil && !errors.Is(e, domain.ErrNotFound) {
			return AuthenticationResult{}, dependencyError("lookup prior OAuth session", e)
		}
	}
	var result AuthenticationResult
	e = s.deps.Work.Within(ctx, func(tx Transaction) error {
		var previousAccount domain.Account
		if previous.Snapshot().ID != "" {
			var err error
			previousAccount, err = tx.Accounts.Account(ctx, string(previous.Snapshot().UserID), true)
			if err != nil {
				return err
			}
		}
		if e := tx.Accounts.LockEmail(ctx, p.Email); e != nil {
			return e
		}
		if _, e := tx.Accounts.AccountByEmail(ctx, p.Email); e == nil {
			return domain.ErrAccountLinkRequired
		} else if !errors.Is(e, domain.ErrNotFound) {
			return e
		}
		if e := tx.Accounts.InsertAccount(ctx, a); e != nil {
			return e
		}
		if previous.Snapshot().ID != "" {
			old, err := tx.Sessions.Session(ctx, string(previous.Snapshot().ID), true)
			if err != nil {
				return err
			}
			if old.IsCurrentFor(previousAccount, seed.now, s.idleTTL) {
				old.Revoke(seed.now)
				if e := tx.Sessions.SaveSession(ctx, old); e != nil {
					return e
				}
			}
		}
		result, e = s.issue(ctx, tx, a, seed, "")
		return e
	})
	if e != nil {
		return AuthenticationResult{}, dependencyError("register external account", e)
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
		a, e := tx.Accounts.Account(ctx, id, true)
		if e != nil {
			return e
		}
		if e := a.UnbindGitHub(); e != nil {
			return e
		}
		return tx.Accounts.SaveAccount(ctx, a)
	}))
}
func recentAuthentication(authTime int64, now time.Time) bool {
	at := time.Unix(authTime, 0)
	return authTime > 0 && !at.After(now) && now.Sub(at) <= 10*time.Minute
}

func EncodeFlow(v OAuthFlow) (string, error) { b, e := json.Marshal(v); return string(b), e }
func DecodeFlow(v string) (OAuthFlow, error) {
	var f OAuthFlow
	e := json.Unmarshal([]byte(v), &f)
	return f, e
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
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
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
