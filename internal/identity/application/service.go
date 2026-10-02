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
	"log/slog"
	"net/url"
	"strings"
	"time"

	identitycrypto "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/cryptoutil"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	securitycrypto "github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
)

type Service struct {
	store           Store
	crypto          *securitycrypto.Crypto
	mailer          Mailer
	github          GitHubProvider
	webURL          string
	idleTTL, maxTTL time.Duration
	hashSlots       chan struct{}
}

// New constructs the identity application service with validated secret material.
// New 使用已校验的密钥构造身份应用服务。
func New(store Store, mailer Mailer, github GitHubProvider, encryptionKey []byte, webURL string, idleTTL, maxTTL time.Duration) (*Service, error) {
	if store == nil || len(encryptionKey) != 32 || idleTTL <= 0 || maxTTL < idleTTL {
		return nil, errors.New("invalid identity service dependencies or settings")
	}
	return &Service{store: store, crypto: securitycrypto.NewCrypto(encryptionKey), mailer: mailer, github: github, webURL: strings.TrimRight(webURL, "/"), idleTTL: idleTTL, maxTTL: maxTTL, hashSlots: make(chan struct{}, 4)}, nil
}

func (s *Service) Register(ctx context.Context, email string) error {
	normalized, err := domain.NormalizeEmail(email)
	if err != nil {
		return err
	}
	exists, err := s.store.EmailExists(ctx, normalized)
	if err != nil {
		return dependencyError("check registration address", err)
	}
	if exists {
		return nil
	}
	token, err := randomSecret()
	if err != nil {
		return err
	}
	link := s.webURL + "/verify-email?token=" + url.QueryEscape(token)
	body := fmt.Sprintf("Verify your Knowledge-Core email address: %s\nThis link expires in 24 hours.", link)
	sealedBody, err := s.crypto.Seal(body)
	if err != nil {
		return fmt.Errorf("protect verification email: %w", err)
	}
	now := time.Now().UTC()
	tokenID, err := securitycrypto.NewID()
	if err != nil {
		return err
	}
	messageID, err := securitycrypto.NewID()
	if err != nil {
		return err
	}
	if err := s.store.CreateTokenAndMail(ctx, Token{ID: tokenID, Email: normalized, Purpose: "email-verification", Hash: digest(token), ExpiresAt: now.Add(24 * time.Hour).Unix()}, OutboxMessage{ID: messageID, Recipient: normalized, Subject: "Verify your email address", Body: sealedBody, AvailableAt: now.Unix(), ExpiresAt: now.Add(24 * time.Hour).Unix()}); err != nil {
		return dependencyError("queue verification email", err)
	}
	return nil
}

func (s *Service) ConfirmRegistration(ctx context.Context, token, password, name string) (User, error) {
	if token == "" || len(token) > 128 {
		return User{}, domain.ErrInvalidToken
	}
	if err := domain.ValidatePassword(password); err != nil {
		return User{}, err
	}
	name = strings.TrimSpace(name)
	if err := domain.ValidateDisplayName(name); err != nil {
		return User{}, err
	}
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return User{}, err
	}
	user, err := s.store.ConsumeRegistration(ctx, digest(token), hash, name, time.Now().UTC().Format(time.RFC3339Nano))
	if err != nil {
		return User{}, dependencyError("complete account registration", err)
	}
	return user, nil
}

func (s *Service) ResendVerification(ctx context.Context, email string) error {
	return s.Register(ctx, email)
}

func (s *Service) Login(ctx context.Context, email, password string) (User, Session, string, error) {
	normalized, err := domain.NormalizeEmail(email)
	if err != nil {
		return User{}, Session{}, "", domain.ErrInvalidCredentials
	}
	record, err := s.store.LoginRecord(ctx, normalized)
	if err != nil {
		return User{}, Session{}, "", dependencyError("load login record", err)
	}
	encoded := record.PasswordHash
	if encoded == "" {
		encoded = identitycrypto.DummyPasswordHash()
	}
	valid, verifyErr := s.verifyPassword(ctx, encoded, password)
	if verifyErr != nil {
		return User{}, Session{}, "", fmt.Errorf("verify password: %w", verifyErr)
	}
	if !valid || !record.User.CanAuthenticate() {
		return User{}, Session{}, "", domain.ErrInvalidCredentials
	}
	return s.newSession(ctx, record.User)
}

func (s *Service) newSession(ctx context.Context, user User) (User, Session, string, error) {
	raw, err := randomSecret()
	if err != nil {
		return User{}, Session{}, "", err
	}
	csrf, err := randomSecret()
	if err != nil {
		return User{}, Session{}, "", err
	}
	now := time.Now().UTC()
	sessionID, err := securitycrypto.NewID()
	if err != nil {
		return User{}, Session{}, "", err
	}
	session := Session{ID: sessionID, UserID: user.ID, TokenHash: digest(raw), SecurityVersion: user.SecurityVersion, AuthTime: now.Unix(), ExpiresAt: now.Add(s.maxTTL).Unix(), LastSeenAt: now.Unix(), CSRFHash: digest(csrf)}
	if err := s.store.CreateSession(ctx, user, session); err != nil {
		return User{}, Session{}, "", dependencyError("create browser session", err)
	}
	return user, session, raw + "." + csrf, nil
}

func (s *Service) Authenticate(ctx context.Context, cookie string) (User, Session, error) {
	if len(cookie) != 43 || strings.Contains(cookie, ".") {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	now := time.Now().UTC()
	session, user, err := s.store.Authenticate(ctx, digest(cookie), now.Unix())
	if err != nil {
		return User{}, Session{}, dependencyError("authenticate browser session", err)
	}
	if !session.IsCurrentFor(user, now, s.idleTTL) {
		return User{}, Session{}, domain.ErrInvalidToken
	}
	if now.Sub(time.Unix(session.LastSeenAt, 0)) >= time.Minute {
		if err := s.store.TouchSession(ctx, session.ID, now.Unix()); err != nil {
			return User{}, Session{}, dependencyError("refresh browser session", err)
		}
	}
	return user, session, nil
}
func (s *Service) VerifyCSRF(session Session, token string) bool {
	if len(token) != 43 || len(session.CSRFHash) != 64 {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(session.CSRFHash), []byte(digest(token))) == 1
}
func (s *Service) IssueAnonymousCSRF() (string, error) { return randomSecret() }
func (s *Service) RotateCSRF(ctx context.Context, session Session) (string, error) {
	token, err := randomSecret()
	if err != nil {
		return "", err
	}
	if err := s.store.SetSessionCSRF(ctx, session.ID, digest(token)); err != nil {
		return "", dependencyError("rotate CSRF token", err)
	}
	return token, nil
}
func (s *Service) Logout(ctx context.Context, userID, sessionID string) error {
	return dependencyError("revoke browser session", s.store.RevokeSession(ctx, userID, sessionID, time.Now().UTC().Unix()))
}
func (s *Service) LogoutAll(ctx context.Context, userID string) error {
	return dependencyError("revoke user sessions", s.store.RevokeAll(ctx, userID, time.Now().UTC().Unix()))
}
func (s *Service) Sessions(ctx context.Context, userID string) ([]Session, error) {
	sessions, err := s.store.ListSessions(ctx, userID, time.Now().UTC().Unix())
	return sessions, dependencyError("list browser sessions", err)
}
func (s *Service) Me(ctx context.Context, userID string) (User, error) {
	user, err := s.store.User(ctx, userID)
	return user, dependencyError("load current user", err)
}

func (s *Service) RequestPasswordReset(ctx context.Context, email string) error {
	normalized, err := domain.NormalizeEmail(email)
	if err != nil {
		return nil
	}
	token, err := randomSecret()
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	link := s.webURL + "/reset-password?token=" + url.QueryEscape(token)
	body := fmt.Sprintf("Reset your Knowledge-Core password: %s\nThis link expires in 30 minutes.", link)
	sealedBody, err := s.crypto.Seal(body)
	if err != nil {
		return err
	}
	tokenID, err := securitycrypto.NewID()
	if err != nil {
		return err
	}
	messageID, err := securitycrypto.NewID()
	if err != nil {
		return err
	}
	return dependencyError("queue password reset email", s.store.RequestReset(ctx, normalized, Token{ID: tokenID, Email: normalized, Purpose: "password-reset", Hash: digest(token), ExpiresAt: now.Add(30 * time.Minute).Unix()}, OutboxMessage{ID: messageID, Recipient: normalized, Subject: "Reset your password", Body: sealedBody, AvailableAt: now.Unix(), ExpiresAt: now.Add(30 * time.Minute).Unix()}))
}

func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if token == "" || len(token) > 128 {
		return domain.ErrInvalidToken
	}
	if err := domain.ValidatePassword(password); err != nil {
		return err
	}
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return err
	}
	_, err = s.store.ResetPassword(ctx, digest(token), hash, time.Now().UTC().Unix())
	return dependencyError("reset account password", err)
}
func (s *Service) ChangePassword(ctx context.Context, userID, current, password string) (Session, string, error) {
	if err := domain.ValidatePassword(password); err != nil {
		return Session{}, "", err
	}
	record, err := s.store.LoginRecordByID(ctx, userID)
	if err != nil {
		return Session{}, "", dependencyError("load password credential", err)
	}
	ok, err := s.verifyPassword(ctx, record.PasswordHash, current)
	if err != nil {
		if errors.Is(err, domain.ErrUnavailable) {
			return Session{}, "", err
		}
		return Session{}, "", domain.ErrInvalidCredentials
	}
	if !ok {
		return Session{}, "", domain.ErrInvalidCredentials
	}
	hash, err := s.hashPassword(ctx, password)
	if err != nil {
		return Session{}, "", err
	}
	if err := s.store.ChangePassword(ctx, userID, record.PasswordHash, record.User.SecurityVersion, hash, time.Now().UTC().Unix()); err != nil {
		return Session{}, "", dependencyError("change account password", err)
	}
	user, err := record.User.NextSecurityVersion()
	if err != nil {
		return Session{}, "", err
	}
	_, session, secret, err := s.newSession(ctx, user)
	return session, secret, err
}

// Reauthenticate validates the current password, rotates the session, and returns a fresh CSRF secret.
// Reauthenticate 校验当前密码、轮换会话并返回新的 CSRF 令牌。
func (s *Service) Reauthenticate(ctx context.Context, userID, sessionID, password string) (Session, string, error) {
	record, err := s.store.LoginRecordByID(ctx, userID)
	if err != nil {
		return Session{}, "", dependencyError("load reauthentication credential", err)
	}
	ok, err := s.verifyPassword(ctx, record.PasswordHash, password)
	if err != nil {
		if errors.Is(err, domain.ErrUnavailable) {
			return Session{}, "", err
		}
		return Session{}, "", domain.ErrInvalidCredentials
	}
	if !ok {
		return Session{}, "", domain.ErrInvalidCredentials
	}
	if err := s.store.RevokeSession(ctx, userID, sessionID, time.Now().UTC().Unix()); err != nil {
		return Session{}, "", dependencyError("rotate reauthenticated session", err)
	}
	_, session, secret, err := s.newSession(ctx, record.User)
	return session, secret, err
}

func (s *Service) RunOutbox(ctx context.Context, log *slog.Logger) {
	if s.mailer == nil {
		return
	}
	for ctx.Err() == nil {
		msg, err := s.store.ClaimMail(ctx, time.Now().UTC().Unix())
		if err != nil {
			if log != nil {
				log.ErrorContext(ctx, "email outbox claim failed", "error_type", fmt.Sprintf("%T", err))
			}
			wait(ctx, time.Second)
			continue
		}
		if msg == nil {
			wait(ctx, time.Second)
			continue
		}
		msg.Body, err = s.crypto.Open(msg.Body)
		if err == nil {
			err = s.mailer.Send(ctx, msg.Recipient, msg.Subject, msg.Body)
		}
		if err == nil {
			err = s.store.CompleteMail(ctx, msg.ID)
		}
		if err != nil {
			delays := []time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute}
			attempt := min(max(msg.Attempts-1, 0), len(delays)-1)
			if retryErr := s.store.RetryMail(ctx, msg.ID, time.Now().UTC().Add(delays[attempt]).Unix()); retryErr != nil && log != nil {
				log.ErrorContext(ctx, "email outbox retry update failed", "message_id", msg.ID, "error_type", fmt.Sprintf("%T", retryErr))
			} else if log != nil {
				log.ErrorContext(ctx, "email delivery failed", "message_id", msg.ID, "error_type", fmt.Sprintf("%T", err))
			}
		}
	}
}

func (s *Service) hashPassword(ctx context.Context, password string) (string, error) {
	select {
	case s.hashSlots <- struct{}{}:
	default:
		return "", domain.ErrUnavailable
	}
	defer func() { <-s.hashSlots }()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return identitycrypto.HashPassword(password)
}
func (s *Service) verifyPassword(ctx context.Context, encoded, password string) (bool, error) {
	select {
	case s.hashSlots <- struct{}{}:
	default:
		return false, domain.ErrUnavailable
	}
	defer func() { <-s.hashSlots }()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	tooLong := len(password) > 512
	if tooLong {
		password = ""
	}
	valid, err := identitycrypto.VerifyPassword(encoded, password)
	return valid && !tooLong, err
}

func (s *Service) BeginGitHub(ctx context.Context, intent, userID, sessionID string, authTime int64) (string, string, error) {
	if s.github == nil {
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
	if err := s.store.SaveOAuthFlow(ctx, digest(state), flow); err != nil {
		return "", "", dependencyError("save GitHub authorization flow", err)
	}
	url, err := s.github.AuthorizationURL(state, challenge)
	if err != nil {
		return "", "", domain.ErrGitHubUnavailable
	}
	return url, browser, nil
}

func (s *Service) CompleteGitHub(ctx context.Context, code, state, browser, cookie string) (User, Session, string, error) {
	if s.github == nil {
		return User{}, Session{}, "", domain.ErrGitHubUnavailable
	}
	if code == "" || len(code) > 2048 || len(state) != 43 || len(browser) != 43 {
		return User{}, Session{}, "", domain.ErrInvalidToken
	}
	flow, err := s.store.ConsumeOAuthFlow(ctx, digest(state))
	if err != nil {
		if errors.Is(err, domain.ErrInvalidToken) {
			return User{}, Session{}, "", domain.ErrInvalidToken
		}
		return User{}, Session{}, "", dependencyError("consume GitHub authorization flow", err)
	}
	if flow.ExpiresAt < time.Now().UTC().Unix() || subtle.ConstantTimeCompare([]byte(flow.BrowserHash), []byte(digest(browser))) != 1 {
		return User{}, Session{}, "", domain.ErrInvalidToken
	}
	if flow.Intent != "login" && flow.Intent != "link" && flow.Intent != "reauthenticate" {
		return User{}, Session{}, "", domain.ErrInvalidToken
	}
	profile, err := s.github.Exchange(ctx, code, flow.Verifier, "read:user user:email")
	if err != nil {
		return User{}, Session{}, "", domain.ErrUnavailable
	}
	if profile.Subject == "" {
		return User{}, Session{}, "", domain.ErrGitHubEmailMissing
	}
	if profile.EmailVerified {
		profile.Email, err = domain.NormalizeEmail(profile.Email)
		if err != nil {
			profile.EmailVerified = false
			profile.Email = ""
		}
	} else {
		profile.Email = ""
	}
	if flow.Intent == "link" {
		user, current, authErr := s.Authenticate(ctx, cookie)
		if authErr != nil || user.ID != flow.UserID || current.ID != flow.SessionID {
			return User{}, Session{}, "", domain.ErrInvalidToken
		}
		if !recentAuthentication(current.AuthTime, time.Now().UTC()) {
			return User{}, Session{}, "", domain.ErrReauthenticationRequired
		}
		securityVersion, err := s.store.LinkGitHub(ctx, user.ID, profile.Subject, profile.Email)
		if err != nil {
			return User{}, Session{}, "", dependencyError("link GitHub identity", err)
		}
		if err := s.store.RevokeSession(ctx, user.ID, current.ID, time.Now().UTC().Unix()); err != nil {
			return User{}, Session{}, "", dependencyError("rotate linked account session", err)
		}
		updated := user
		updated.SecurityVersion = securityVersion
		return s.newSession(ctx, updated)
	}
	if flow.Intent == "reauthenticate" {
		linkedUser, lookupErr := s.store.FindGitHubUser(ctx, profile.Subject)
		if lookupErr != nil {
			if errors.Is(lookupErr, domain.ErrNotFound) {
				return User{}, Session{}, "", domain.ErrInvalidToken
			}
			return User{}, Session{}, "", dependencyError("verify linked GitHub identity", lookupErr)
		}
		if linkedUser.ID != flow.UserID {
			return User{}, Session{}, "", domain.ErrInvalidToken
		}
		user, session, authErr := s.Authenticate(ctx, cookie)
		if authErr != nil || user.ID != flow.UserID || session.ID != flow.SessionID {
			return User{}, Session{}, "", domain.ErrInvalidToken
		}
		if err := s.store.RevokeSession(ctx, user.ID, session.ID, time.Now().UTC().Unix()); err != nil {
			return User{}, Session{}, "", dependencyError("rotate reauthenticated session", err)
		}
		return s.newSession(ctx, user)
	}
	if user, err := s.store.FindGitHubUser(ctx, profile.Subject); err == nil {
		return s.newSession(ctx, user)
	} else if !errors.Is(err, domain.ErrNotFound) {
		return User{}, Session{}, "", dependencyError("find GitHub identity", err)
	}
	if !profile.EmailVerified {
		return User{}, Session{}, "", domain.ErrGitHubEmailMissing
	}
	// A verified-email collision is intentionally rejected rather than silently linking identities.
	// 已验证邮箱冲突时明确拒绝，不静默合并身份。
	exists, err := s.store.EmailExists(ctx, profile.Email)
	if err != nil {
		return User{}, Session{}, "", dependencyError("check GitHub account address", err)
	}
	if exists {
		return User{}, Session{}, "", domain.ErrAccountLinkRequired
	}
	name := strings.TrimSpace(profile.Name)
	if domain.ValidateDisplayName(name) != nil {
		name = profile.Email
	}
	newUserID, err := securitycrypto.NewID()
	if err != nil {
		return User{}, Session{}, "", err
	}
	user, err := s.store.CreateGitHubUser(ctx, profile.Subject, profile.Email, name, newUserID, time.Now().UTC().Unix())
	if err != nil {
		return User{}, Session{}, "", dependencyError("create GitHub account", err)
	}
	return s.newSession(ctx, user)
}

func (s *Service) UnlinkGitHub(ctx context.Context, userID string, authTime int64) error {
	if !recentAuthentication(authTime, time.Now().UTC()) {
		return domain.ErrReauthenticationRequired
	}
	return dependencyError("unlink GitHub identity", s.store.UnlinkGitHub(ctx, userID))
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
func wait(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}
