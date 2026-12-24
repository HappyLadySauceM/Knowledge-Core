package application

import (
	"context"
	"errors"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

// authStore records aggregate changes and port calls without claiming database rollback guarantees.
// authStore 记录聚合变化和端口调用，不声称能证明数据库回滚性质。
type authStore struct {
	*registrationStoreStub
	accounts     map[string]domain.Account
	sessions     map[string]domain.Session
	flows        map[string]OAuthFlow
	auditRecords []AuditRecord
	failure      error
	transactions int
}

func (r *authStore) Record(_ context.Context, v AuditRecord) error {
	r.auditRecords = append(r.auditRecords, v)
	return nil
}

func (r *authStore) Account(_ context.Context, id string, _ bool) (domain.Account, error) {
	a, ok := r.accounts[id]
	if !ok {
		return a, domain.ErrNotFound
	}
	return a, nil
}
func (r *authStore) AccountByEmail(_ context.Context, email string) (domain.Account, error) {
	for _, a := range r.accounts {
		if string(a.Snapshot().Email) == email {
			return a, nil
		}
	}
	return domain.Account{}, domain.ErrNotFound
}
func (r *authStore) AccountByUsername(_ context.Context, username string) (domain.Account, error) {
	for _, a := range r.accounts {
		if a.Snapshot().Username == username {
			return a, nil
		}
	}
	return domain.Account{}, domain.ErrNotFound
}
func (r *authStore) AccountByExternal(_ context.Context, provider, subject string) (domain.Account, error) {
	for _, a := range r.accounts {
		if a.Snapshot().Subject(provider) == subject {
			return a, nil
		}
	}
	return domain.Account{}, domain.ErrNotFound
}
func (r *authStore) InsertAccount(_ context.Context, a domain.Account) error {
	r.accounts[string(a.Snapshot().ID)] = a
	return nil
}
func (r *authStore) SaveAccount(ctx context.Context, a domain.Account) error {
	return r.InsertAccount(ctx, a)
}
func (r *authStore) Session(_ context.Context, id string, _ bool) (domain.Session, error) {
	v, ok := r.sessions[id]
	if !ok {
		return v, domain.ErrNotFound
	}
	return v, nil
}
func (r *authStore) SessionByDigest(_ context.Context, hash string) (domain.Session, error) {
	for _, v := range r.sessions {
		if string(v.Snapshot().TokenHash) == hash {
			return v, nil
		}
	}
	return domain.Session{}, domain.ErrNotFound
}
func (r *authStore) ActiveSessions(_ context.Context, id string, now time.Time, idle time.Duration) ([]domain.Session, error) {
	items := make([]domain.Session, 0)
	for _, v := range r.sessions {
		if v.IsCurrentFor(r.accounts[id], now, idle) {
			items = append(items, v)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Snapshot().CreatedAt < items[j].Snapshot().CreatedAt })
	return items, nil
}
func (r *authStore) InsertSession(_ context.Context, v domain.Session) error {
	if r.failure != nil {
		return r.failure
	}
	r.sessions[string(v.Snapshot().ID)] = v
	return nil
}
func (r *authStore) SaveSession(ctx context.Context, v domain.Session) error {
	return r.InsertSession(ctx, v)
}
func (r *authStore) Within(_ context.Context, fn func(Transaction) error) error {
	r.transactions++
	return fn(Transaction{Accounts: r, Sessions: r, Tokens: r.registrationStoreStub, Emails: r.registrationStoreStub, Audit: r})
}
func (r *authStore) SaveOAuthFlow(_ context.Context, key string, v OAuthFlow) error {
	r.flows[key] = v
	return nil
}
func (r *authStore) ConsumeOAuthFlow(_ context.Context, key string) (OAuthFlow, error) {
	v, ok := r.flows[key]
	delete(r.flows, key)
	if !ok {
		return v, domain.ErrInvalidToken
	}
	return v, nil
}

type authPasswords struct {
	valid   bool
	failure error
}

func (p authPasswords) Hash(context.Context, string) (string, error) { return "new-hash", p.failure }
func (p authPasswords) Verify(context.Context, string, string) (bool, error) {
	return p.valid, p.failure
}

type authGitHub struct {
	profile GitHubProfile
	failure error
}

func (g authGitHub) AuthorizationURL(state, challenge string) (string, error) {
	return "https://github.com/login?state=" + state + "&challenge=" + challenge, nil
}
func (g authGitHub) Exchange(context.Context, string, string, string) (GitHubProfile, error) {
	return g.profile, g.failure
}
func authFixture(t *testing.T) (*Service, *authStore, string) {
	t.Helper()
	a, err := domain.NewAccount("00000000-0000-4000-8000-000000000001", "alice@example.com", "", "Alice", "hash", "", "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r := &authStore{registrationStoreStub: &registrationStoreStub{}, accounts: map[string]domain.Account{string(a.Snapshot().ID): a}, sessions: map[string]domain.Session{}, flows: map[string]OAuthFlow{}}
	s, err := New(Dependencies{Accounts: r, Sessions: r, Tokens: r.registrationStoreStub, Flows: r, Work: r, Passwords: authPasswords{valid: true}, EmailPreparer: &emailPreparerStub{}}, "https://app.example.com", 30*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return s, r, string(a.Snapshot().ID)
}

func TestIdentitySessionTTLsMatchTimestampPrecision(t *testing.T) {
	s, _, _ := authFixture(t)
	if _, err := New(s.deps, "https://example.com", 500*time.Millisecond, 500*time.Millisecond); err == nil {
		t.Fatal("subsecond TTL accepted")
	}
	if _, err := New(s.deps, "https://example.com", time.Second, 2*time.Second); err != nil {
		t.Fatal("supported TTL rejected", err)
	}
}
func authLogin(t *testing.T, s *Service) AuthenticationResult {
	t.Helper()
	v, err := s.Login(context.Background(), LoginCommand{Identifier: "alice@example.com", Password: "correct password"})
	if err != nil {
		t.Fatal(err)
	}
	if len(v.SessionToken) != 43 || len(v.CSRFToken) != 43 {
		t.Fatal("missing authentication secrets")
	}
	return v
}
func TestLoginCredentialsAndAdmission(t *testing.T) {
	for _, name := range []string{"wrong password", "missing account", "disabled", "hasher failure"} {
		t.Run(name, func(t *testing.T) {
			s, r, id := authFixture(t)
			want := domain.ErrInvalidCredentials
			switch name {
			case "wrong password":
				s.deps.Passwords = authPasswords{}
			case "missing account":
				delete(r.accounts, id)
			case "disabled":
				v := r.accounts[id].Snapshot()
				v.Status = domain.AccountDisabled
				a, err := domain.RestoreAccount(v)
				if err != nil {
					t.Fatal(err)
				}
				r.accounts[id] = a
			case "hasher failure":
				want = context.Canceled
				s.deps.Passwords = authPasswords{failure: want}
			}
			v, err := s.Login(context.Background(), LoginCommand{Identifier: "alice@example.com", Password: "wrong"})
			if !errors.Is(err, want) || v.SessionToken != "" || r.transactions != 0 {
				t.Fatalf("unexpected login: %+v %v", v, err)
			}
		})
	}
	s, r, id := authFixture(t)
	first := authLogin(t, s)
	second, err := s.Login(context.Background(), LoginCommand{Identifier: "alice@example.com", Password: "correct", PreviousCookie: first.SessionToken})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = s.Authenticate(context.Background(), first.SessionToken); !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatal("replaced session remains valid", err)
	}
	if _, _, err = s.Authenticate(context.Background(), second.SessionToken); err != nil {
		t.Fatal(err)
	}
	for range 11 {
		authLogin(t, s)
	}
	items, err := r.ActiveSessions(context.Background(), id, time.Now(), s.idleTTL)
	if err != nil || len(items) != 10 {
		t.Fatalf("session admission: %d %v", len(items), err)
	}
}
func TestAuthenticateValidityAndRenewal(t *testing.T) {
	for _, name := range []string{"absolute expiry", "idle expiry", "revoked", "version", "disabled", "renew", "renew failure"} {
		t.Run(name, func(t *testing.T) {
			s, r, id := authFixture(t)
			login := authLogin(t, s)
			state := r.sessions[login.Session.ID].Snapshot()
			now := time.Now()
			want := domain.ErrInvalidToken
			switch name {
			case "absolute expiry":
				state.CreatedAt = now.Add(-48 * time.Hour).Unix()
				state.AuthTime = state.CreatedAt
				state.LastSeenAt = state.CreatedAt
				state.ExpiresAt = now.Add(-time.Hour).Unix()
			case "idle expiry":
				state.LastSeenAt = now.Add(-31 * time.Minute).Unix()
				state.CreatedAt = state.LastSeenAt
				state.AuthTime = state.LastSeenAt
			case "revoked":
				at := now.Unix()
				state.RevokedAt = &at
			case "version":
				v := r.accounts[id].Snapshot()
				v.SecurityVersion++
				a, err := domain.RestoreAccount(v)
				if err != nil {
					t.Fatal(err)
				}
				r.accounts[id] = a
			case "disabled":
				v := r.accounts[id].Snapshot()
				v.Status = domain.AccountDisabled
				a, err := domain.RestoreAccount(v)
				if err != nil {
					t.Fatal(err)
				}
				r.accounts[id] = a
			case "renew", "renew failure":
				state.CreatedAt = now.Add(-2 * time.Minute).Unix()
				state.AuthTime = state.CreatedAt
				state.LastSeenAt = state.CreatedAt
				want = nil
				if name == "renew failure" {
					r.failure = context.DeadlineExceeded
					want = r.failure
				}
			}
			v, err := domain.RestoreSession(state)
			if err != nil {
				t.Fatal(err)
			}
			r.sessions[login.Session.ID] = v
			_, session, err := s.Authenticate(context.Background(), login.SessionToken)
			if !errors.Is(err, want) {
				t.Fatalf("Authenticate: %v, want %v", err, want)
			}
			if name == "renew" && session.LastSeenAt <= state.LastSeenAt {
				t.Fatal("session was not renewed")
			}
		})
	}
}
func TestLogoutAndCSRF(t *testing.T) {
	s, r, id := authFixture(t)
	login := authLogin(t, s)
	ctx := context.Background()
	if !s.VerifyCSRF(login.Session, login.CSRFToken) || s.VerifyCSRF(login.Session, strings.Repeat("x", 43)) {
		t.Fatal("CSRF validation")
	}
	raw, err := s.RotateCSRF(ctx, login.Session)
	if err != nil {
		t.Fatal(err)
	}
	_, current, err := s.Authenticate(ctx, login.SessionToken)
	if err != nil || !s.VerifyCSRF(current, raw) || s.VerifyCSRF(current, login.CSRFToken) {
		t.Fatal("rotation did not replace token", err)
	}
	before := r.transactions
	for _, cmd := range []RevokeSessionCommand{{UserID: "bad", SessionID: login.Session.ID}, {UserID: id, SessionID: "bad"}} {
		if err := s.Logout(ctx, cmd); !errors.Is(err, domain.ErrInvalidToken) {
			t.Fatal(err)
		}
	}
	if r.transactions != before {
		t.Fatal("invalid ID reached transaction")
	}
	if err := s.Logout(ctx, RevokeSessionCommand{UserID: id, SessionID: "00000000-0000-4000-8000-000000000099"}); err != nil {
		t.Fatal("missing session is not idempotent", err)
	}
	state := r.sessions[login.Session.ID].Snapshot()
	state.UserID = "00000000-0000-4000-8000-000000000002"
	v, err := domain.RestoreSession(state)
	if err != nil {
		t.Fatal(err)
	}
	r.sessions[login.Session.ID] = v
	if err := s.Logout(ctx, RevokeSessionCommand{UserID: id, SessionID: login.Session.ID}); !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatal("foreign session revoked", err)
	}
	state.UserID = domain.AccountID(id)
	v, err = domain.RestoreSession(state)
	if err != nil {
		t.Fatal(err)
	}
	r.sessions[login.Session.ID] = v
	for range 2 {
		if err := s.Logout(ctx, RevokeSessionCommand{UserID: id, SessionID: login.Session.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := s.Authenticate(ctx, login.SessionToken); !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatal(err)
	}
	if _, err := s.RotateCSRF(ctx, login.Session); !errors.Is(err, domain.ErrInvalidToken) {
		t.Fatal("revoked CSRF rotation", err)
	}
}
func TestGitHubCompletionPaths(t *testing.T) {
	for _, name := range []string{"existing", "register", "link", "reauthenticate", "wrong subject", "browser mismatch", "expired", "missing email", "exchange canceled", "insert failure"} {
		t.Run(name, func(t *testing.T) {
			s, r, id := authFixture(t)
			login := authLogin(t, s)
			profile := GitHubProfile{Subject: "github-123", Email: "github@example.com", Name: "GitHub", EmailVerified: true}
			s.deps.GitHub = authGitHub{profile: profile}
			intent := "login"
			want := error(nil)
			switch name {
			case "existing", "reauthenticate", "wrong subject":
				a := r.accounts[id]
				if err := a.BindGitHub(profile.Subject, profile.Email); err != nil {
					t.Fatal(err)
				}
				r.accounts[id] = a
				if name != "existing" {
					login = authLogin(t, s)
					intent = "reauthenticate"
				}
				if name == "wrong subject" {
					profile.Subject = "other"
					s.deps.GitHub = authGitHub{profile: profile}
					want = domain.ErrInvalidToken
				}
			case "link":
				intent = "link"
			case "missing email":
				profile.EmailVerified = false
				s.deps.GitHub = authGitHub{profile: profile}
				want = domain.ErrGitHubEmailMissing
			case "exchange canceled":
				s.deps.GitHub = authGitHub{failure: context.Canceled}
				want = context.Canceled
			case "insert failure":
				r.failure = context.DeadlineExceeded
				want = r.failure
			}
			authURL, browser, err := s.BeginGitHub(context.Background(), BeginGitHubCommand{Intent: intent, UserID: id, SessionID: login.Session.ID, AuthTime: login.Session.AuthTime})
			if err != nil {
				t.Fatal(err)
			}
			parsed, err := url.Parse(authURL)
			if err != nil {
				t.Fatal(err)
			}
			state := parsed.Query().Get("state")
			if name == "browser mismatch" {
				browser = strings.Repeat("x", 43)
				want = domain.ErrInvalidToken
			}
			if name == "expired" {
				flow := r.flows[digest(state)]
				flow.ExpiresAt = time.Now().Add(-time.Second).Unix()
				r.flows[digest(state)] = flow
				want = domain.ErrInvalidToken
			}
			result, err := s.CompleteGitHub(context.Background(), CompleteGitHubCommand{Code: "code", State: state, Browser: browser, Cookie: login.SessionToken})
			if !errors.Is(err, want) {
				t.Fatalf("completion %v, want %v", err, want)
			}
			if want == nil {
				if result.SessionToken == "" {
					t.Fatal("missing new session")
				}
				if name == "register" && result.User.ID == id {
					t.Fatal("registration reused account")
				}
				if name == "link" && r.accounts[id].Snapshot().GitHubSubject != profile.Subject {
					t.Fatal("identity not bound")
				}
			} else if result.SessionToken != "" {
				t.Fatal("failure exposed token")
			}
			if _, err := s.CompleteGitHub(context.Background(), CompleteGitHubCommand{Code: "code", State: state, Browser: browser}); !errors.Is(err, domain.ErrInvalidToken) {
				t.Fatal("flow replay", err)
			}
		})
	}
}
func TestSessionListsAndRevocation(t *testing.T) {
	s, _, id := authFixture(t)
	items, err := s.Sessions(context.Background(), id)
	if err != nil || items == nil || len(items) != 0 {
		t.Fatal("empty session list", err)
	}
	for range 3 {
		authLogin(t, s)
	}
	if err := s.LogoutAll(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	items, err = s.Sessions(context.Background(), id)
	if err != nil || len(items) != 0 {
		t.Fatal("logout all", err)
	}
	if _, err := s.Me(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

type registrationStoreStub struct {
	AccountRepository
	SessionRepository
	TokenRepository
	FlowStore
	token    domain.ActionToken
	mail     notification.PreparedEmail
	account  domain.Account
	hasUser  bool
	inserted int
}

func (s *registrationStoreStub) AccountByEmail(context.Context, string) (domain.Account, error) {
	if s.account.Snapshot().ID == "" {
		return domain.Account{}, domain.ErrNotFound
	}
	return s.account, nil
}
func (s *registrationStoreStub) Account(context.Context, string, bool) (domain.Account, error) {
	return s.account, nil
}
func (s *registrationStoreStub) LockEmail(context.Context, string) error { return nil }
func (s *registrationStoreStub) HasAccounts(context.Context) (bool, error) {
	return s.hasUser, nil
}
func (s *registrationStoreStub) InsertAccount(_ context.Context, a domain.Account) error {
	s.inserted++
	s.account = a
	return nil
}
func (s *registrationStoreStub) InvalidateTokens(context.Context, string, domain.TokenPurpose, time.Time) error {
	return nil
}
func (s *registrationStoreStub) InsertToken(_ context.Context, v domain.ActionToken) error {
	s.token = v
	return nil
}
func (s *registrationStoreStub) Enqueue(_ context.Context, v notification.PreparedEmail) error {
	s.mail = v
	return nil
}
func (s *registrationStoreStub) Within(ctx context.Context, fn func(Transaction) error) error {
	return fn(Transaction{InitialOrganization: organizationInitializerStub{}, Accounts: s, Sessions: s, Tokens: s, Emails: s})
}

type organizationInitializerStub struct{}

func (organizationInitializerStub) Initialize(context.Context, organization.InitializationCommand) (organization.InitialOrganization, error) {
	return organization.InitialOrganization{ID: "org-id", Name: "Blog"}, nil
}

type testPasswords struct{}

func (testPasswords) Hash(context.Context, string) (string, error)         { return "hash", nil }
func (testPasswords) Verify(context.Context, string, string) (bool, error) { return true, nil }

type emailPreparerStub struct{ command notification.EmailCommand }

func (s *emailPreparerStub) Prepare(_ context.Context, c notification.EmailCommand) (notification.PreparedEmail, error) {
	s.command = c
	return notification.PreparedEmail{ID: "email-id", Recipient: c.Recipient, Subject: "fixed subject", Ciphertext: "protected-body", AvailableAt: c.AvailableAt, ExpiresAt: c.ExpiresAt}, nil
}
func testService(t *testing.T, r *registrationStoreStub, p *emailPreparerStub, github GitHubProvider) *Service {
	t.Helper()
	s, e := New(Dependencies{Accounts: r, Sessions: r, Tokens: r, Flows: r, Work: r, Passwords: testPasswords{}, EmailPreparer: p, GitHub: github}, "https://app.example.com", 30*time.Minute, 7*24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

// TestRegistrationPreparesVerificationNotification protects the verification-token notification contract.
// TestRegistrationPreparesVerificationNotification 保护验证令牌通知契约。
func TestRegistrationPreparesVerificationNotification(t *testing.T) {
	r := &registrationStoreStub{}
	p := &emailPreparerStub{}
	s := testService(t, r, p, nil)
	if e := s.Register(context.Background(), "Alice@example.com"); e != nil {
		t.Fatal(e)
	}
	link := p.command.Variables["action_url"]
	if !strings.HasPrefix(link, "https://app.example.com/verify-email?token=") {
		t.Fatal("wrong verification URL")
	}
	if digest(tokenFromURL(t, link)) != string(r.token.Snapshot().Hash) {
		t.Fatal("token digest mismatch")
	}
	if r.mail.Ciphertext != "protected-body" || p.command.Template != notification.TemplateEmailVerification {
		t.Fatal("wrong template handoff")
	}
}

// TestPasswordResetPreparesResetNotification protects the reset-token notification contract.
// TestPasswordResetPreparesResetNotification 保护重置令牌通知契约。
func TestPasswordResetPreparesResetNotification(t *testing.T) {
	a, e := domain.NewAccount("00000000-0000-4000-8000-000000000001", "alice@example.com", "", "Alice", "hash", "", "", false, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	r := &registrationStoreStub{account: a}
	p := &emailPreparerStub{}
	s := testService(t, r, p, nil)
	if e := s.RequestPasswordReset(context.Background(), "Alice@example.com"); e != nil {
		t.Fatal(e)
	}
	if digest(tokenFromURL(t, p.command.Variables["action_url"])) != string(r.token.Snapshot().Hash) || p.command.Template != notification.TemplatePasswordReset {
		t.Fatal("reset handoff mismatch")
	}
}
func tokenFromURL(t *testing.T, raw string) string {
	t.Helper()
	p, e := url.Parse(raw)
	if e != nil || p.Query().Get("token") == "" {
		t.Fatal("missing token")
	}
	return p.Query().Get("token")
}
func TestGitHubLinkRequiresRecentAuthentication(t *testing.T) {
	s := testService(t, &registrationStoreStub{}, &emailPreparerStub{}, githubProviderStub{})
	for _, auth := range []int64{time.Now().Add(-11 * time.Minute).Unix(), time.Now().Add(time.Minute).Unix()} {
		if _, _, e := s.BeginGitHub(context.Background(), BeginGitHubCommand{Intent: "link", UserID: "user", SessionID: "session", AuthTime: auth}); !errors.Is(e, domain.ErrReauthenticationRequired) {
			t.Fatalf("unexpected error: %v", e)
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

func TestPasswordChangeAndReauthentication(t *testing.T) {
	for _, operation := range []string{"change", "reauthenticate"} {
		t.Run(operation, func(t *testing.T) {
			s, r, id := authFixture(t)
			old := authLogin(t, s)
			ctx := context.Background()
			var result AuthenticationResult
			var err error
			if operation == "change" {
				result, err = s.ChangePassword(ctx, ChangePasswordCommand{UserID: id, CurrentPassword: "correct", NewPassword: "new secure passphrase"})
			} else {
				result, err = s.Reauthenticate(ctx, ReauthenticateCommand{UserID: id, SessionID: old.Session.ID, Password: "correct"})
			}
			if err != nil || result.SessionToken == "" || result.Session.ID == old.Session.ID {
				t.Fatal("missing replacement authentication", err)
			}
			if _, _, err := s.Authenticate(ctx, old.SessionToken); !errors.Is(err, domain.ErrInvalidToken) {
				t.Fatal("old session retained", err)
			}
			if _, _, err := s.Authenticate(ctx, result.SessionToken); err != nil {
				t.Fatal("new session invalid", err)
			}
			if operation == "change" && r.accounts[id].Snapshot().SecurityVersion != 2 {
				t.Fatal("password change did not invalidate security version")
			}
			s.deps.Passwords = authPasswords{}
			if _, err := s.Reauthenticate(ctx, ReauthenticateCommand{UserID: id, SessionID: result.Session.ID, Password: "wrong"}); !errors.Is(err, domain.ErrInvalidCredentials) {
				t.Fatal("wrong reauthentication accepted", err)
			}
		})
	}
}
func TestCSRFRotationFailureReturnsNoSecret(t *testing.T) {
	s, r, _ := authFixture(t)
	old := authLogin(t, s)
	r.failure = context.Canceled
	raw, err := s.RotateCSRF(context.Background(), old.Session)
	if raw != "" || !errors.Is(err, context.Canceled) {
		t.Fatal("failed rotation exposed secret", err)
	}
	if r.sessions[old.Session.ID].Snapshot().CSRFHash != domain.Digest(old.Session.CSRFHash) {
		t.Fatal("failed rotation changed CSRF state")
	}
}

// TestLoginAcceptsUsernameOrEmailIdentifier protects the dual sign-in identifier paths.
// TestLoginAcceptsUsernameOrEmailIdentifier 保护用户名与邮箱双登录路径。
func TestLoginAcceptsUsernameOrEmailIdentifier(t *testing.T) {
	s, r, _ := authFixture(t)
	usernamed, err := domain.NewAccount("00000000-0000-4000-8000-000000000002", "bob@example.com", "bob.k", "Bob", "hash", "", "", false, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	r.accounts[string(usernamed.Snapshot().ID)] = usernamed
	if _, err := s.Login(context.Background(), LoginCommand{Identifier: "  Bob.K  ", Password: "any"}); err != nil {
		t.Fatal("username sign-in rejected", err)
	}
	if _, err := s.Login(context.Background(), LoginCommand{Identifier: "bob@example.com", Password: "any"}); err != nil {
		t.Fatal("email sign-in rejected", err)
	}
	if _, err := s.Login(context.Background(), LoginCommand{Identifier: "alice", Password: "any"}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatal("unknown username accepted", err)
	}
	if _, err := s.Login(context.Background(), LoginCommand{Identifier: "invalid name!", Password: "any"}); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatal("malformed identifier accepted", err)
	}
}

// TestInitializeOwnerDefaultCredentialForcesFirstLoginChange protects the default site initialization contract.
// TestInitializeOwnerDefaultCredentialForcesFirstLoginChange 保护默认站点初始化契约。
func TestInitializeOwnerDefaultCredentialForcesFirstLoginChange(t *testing.T) {
	r := &registrationStoreStub{}
	s := testService(t, r, &emailPreparerStub{}, nil)
	result, err := s.InitializeOwner(context.Background(), InitializeCommand{Username: "Owner", Email: "KnowledgeCore@knowledge-core.local", DisplayName: "KnowledgeCore", OrganizationName: "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	if result.UserID == "" || result.OrganizationID != "org-id" || r.inserted != 1 {
		t.Fatal("default initialization result", result, r.inserted)
	}
	if !r.account.Snapshot().MustChangePassword {
		t.Fatal("default credential account missed the forced change flag")
	}
	if r.account.Snapshot().PasswordHash == "" {
		t.Fatal("default credential account missed its credential")
	}

	repeat := &registrationStoreStub{hasUser: true}
	again := testService(t, repeat, &emailPreparerStub{}, nil)
	if _, err := again.InitializeOwner(context.Background(), InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "a-very-long-passphrase", DisplayName: "Owner", OrganizationName: "Blog"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatal("initialization repeated", err)
	}

	explicit := &registrationStoreStub{}
	service := testService(t, explicit, &emailPreparerStub{}, nil)
	if _, err := service.InitializeOwner(context.Background(), InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "a-very-long-passphrase", DisplayName: "Owner", OrganizationName: "Blog"}); err != nil {
		t.Fatal(err)
	}
	if explicit.account.Snapshot().MustChangePassword {
		t.Fatal("explicit password forced a change")
	}
	if _, err := service.InitializeOwner(context.Background(), InitializeCommand{Username: "Owner", Email: "owner2@example.com", Password: "short", DisplayName: "Owner", OrganizationName: "Blog"}); !errors.Is(err, domain.ErrInvalidPassword) {
		t.Fatal("weak explicit password accepted", err)
	}
	if explicit.inserted != 1 {
		t.Fatal("rejected password inserted an account", explicit.inserted)
	}
}
