package assembly_test

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"

	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idomain "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	ninfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"

	"github.com/redis/go-redis/v9"
)

// TestAccountSaveRejectsStaleCredentials exercises repository fencing without relying on a locking read.
// TestAccountSaveRejectsStaleCredentials 验证仓储无需依赖加锁读取也能拒绝陈旧凭据覆盖。
func TestAccountSaveRejectsStaleCredentials(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "version@example.com")
			first, err := f.ids.Account(f.ctx, string(a.Snapshot().ID), false)
			if err != nil {
				t.Fatal(err)
			}
			stale, err := f.ids.Account(f.ctx, string(a.Snapshot().ID), false)
			if err != nil {
				t.Fatal(err)
			}
			if err := first.ResetPassword("hashed:first replacement"); err != nil {
				t.Fatal(err)
			}
			if err := stale.ResetPassword("hashed:stale replacement"); err != nil {
				t.Fatal(err)
			}
			work := assembly.NewIdentityWork(f.db, nil)
			if err := work.Within(f.ctx, func(tx identity.Transaction) error { return tx.Accounts.SaveAccount(f.ctx, first) }); err != nil {
				t.Fatal(err)
			}
			if err := work.Within(f.ctx, func(tx identity.Transaction) error { return tx.Accounts.SaveAccount(f.ctx, stale) }); !errors.Is(err, idomain.ErrConflict) {
				t.Fatalf("stale write = %v; want conflict", err)
			}
			stored, err := f.ids.Account(f.ctx, string(a.Snapshot().ID), false)
			if err != nil {
				t.Fatal(err)
			}
			if got := stored.Snapshot(); got.SecurityVersion != 2 || got.PasswordHash != "hashed:first replacement" {
				t.Fatal("stale save changed committed account state")
			}
		})
	}
}

func TestLoginReplacementFailureAndCrossAccountRotation(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "one@example.com")
			b := f.account(t, "two@example.com")
			old := f.login(t, a)
			cmd := identity.LoginCommand{Identifier: string(b.Snapshot().Email), Password: "original passphrase", PreviousCookie: old.SessionToken}
			if result, e := f.failingIdentity(t).Login(f.ctx, cmd); !errors.Is(e, identity.ErrUnavailable) || result.SessionToken != "" || result.CSRFToken != "" {
				t.Fatal(e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); e != nil {
				t.Fatal("replacement failure revoked old session", e)
			}
			cmd.Password = "incorrect"
			if _, e := f.identity.Login(f.ctx, cmd); !errors.Is(e, identity.ErrInvalidCredentials) {
				t.Fatal(e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); e != nil {
				t.Fatal("failed credentials revoked old session", e)
			}
			cmd.Password = "original passphrase"
			next, e := f.identity.Login(f.ctx, cmd)
			if e != nil {
				t.Fatal(e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("old cross-account session retained", e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, next.SessionToken); e != nil {
				t.Fatal(e)
			}
			if _, e := f.identity.Reauthenticate(f.ctx, identity.ReauthenticateCommand{UserID: old.User.ID, SessionID: old.Session.ID, Password: "original passphrase"}); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("revoked session reauthenticated", e)
			}
		})
	}
}

type pausedPasswords struct {
	passwordStub
	entered chan struct{}
	release chan struct{}
}

func (p pausedPasswords) Verify(ctx context.Context, hash, value string) (bool, error) {
	close(p.entered)
	select {
	case <-p.release:
		return p.passwordStub.Verify(ctx, hash, value)
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// TestPasswordChangeRacingWithLogin forces verification against a stale credential snapshot.
// TestPasswordChangeRacingWithLogin 强制登录使用改密前的凭据快照验证。
func TestPasswordChangeRacingWithLogin(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "race@example.com")
			old := f.login(t, a)
			p := pausedPasswords{entered: make(chan struct{}), release: make(chan struct{})}
			s, e := identity.New(identity.Dependencies{Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: f.ids, Work: assembly.NewIdentityWork(f.db, nil), Passwords: p, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
			if e != nil {
				t.Fatal(e)
			}
			result := make(chan error, 1)
			go func() {
				_, e := s.Login(f.ctx, identity.LoginCommand{Identifier: string(a.Snapshot().Email), Password: "original passphrase"})
				result <- e
			}()
			select {
			case <-p.entered:
			case <-f.ctx.Done():
				t.Fatal(f.ctx.Err())
			}
			next, e := f.identity.ChangePassword(f.ctx, identity.ChangePasswordCommand{UserID: old.User.ID, CurrentPassword: "original passphrase", NewPassword: "new secure passphrase"})
			close(p.release)
			loginErr := <-result
			if e != nil {
				t.Fatal(e)
			}
			if !errors.Is(loginErr, identity.ErrInvalidCredentials) {
				t.Fatal("stale credentials admitted", loginErr)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal(e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, next.SessionToken); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestPasswordResetTokenHasOneWinner(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "reset@example.com")
			old := f.login(t, a)
			if e := f.identity.RequestPasswordReset(f.ctx, string(a.Snapshot().Email)); e != nil {
				t.Fatal(e)
			}
			raw := f.mail.token(t)
			results := make(chan error, 2)
			start := make(chan struct{})
			for range 2 {
				go func() {
					<-start
					results <- f.identity.ResetPassword(f.ctx, identity.ResetPasswordCommand{Token: raw, Password: "reset secure passphrase"})
				}()
			}
			close(start)
			winners := 0
			for range 2 {
				if e := <-results; e == nil {
					winners++
				} else if !errors.Is(e, identity.ErrInvalidToken) {
					t.Fatal(e)
				}
			}
			if winners != 1 {
				t.Fatalf("reset winners=%d", winners)
			}
			after, e := f.ids.Account(f.ctx, old.User.ID, false)
			if e != nil || after.Snapshot().SecurityVersion != 2 {
				t.Fatal("reset version mismatch", e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("reset retained old session", e)
			}
		})
	}
}

type githubStub struct{}

func (githubStub) AuthorizationURL(state, challenge string) (string, error) {
	return "https://github.com/login/oauth/authorize?state=" + url.QueryEscape(state) + "&code_challenge=" + url.QueryEscape(challenge), nil
}
func (githubStub) Exchange(context.Context, string, string, string) (identity.GitHubProfile, error) {
	return identity.GitHubProfile{Subject: "123456", Email: "github@example.com", Name: "GitHub", EmailVerified: true}, nil
}

func TestGitHubBindingFailureKeepsCredentialsAndSession(t *testing.T) {
	for _, databaseBackend := range []string{"sqlite", "postgres"} {
		for _, cacheBackend := range []string{"memory", "redis"} {
			t.Run(databaseBackend+"/"+cacheBackend, func(t *testing.T) {
				f := organizationFixture(t, databaseBackend)
				var cache ephemeral.Store = ephemeral.NewMemory(100)
				if cacheBackend == "redis" {
					address := os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_ADDR")
					if address == "" {
						t.Skip("set KNOWLEDGE_CORE_REDIS_TEST_ADDR to disposable Redis")
					}
					cache = ephemeral.NewRedis(redis.NewClient(&redis.Options{Addr: address, Password: os.Getenv("KNOWLEDGE_CORE_REDIS_TEST_PASSWORD")}))
				}
				t.Cleanup(func() { _ = cache.Close() })
				flowStore := idinfra.NewStore(f.db, cache)
				a := f.account(t, "binding@example.com")
				old := f.login(t, a)
				newService := func(work identity.UnitOfWork) *identity.Service {
					s, e := identity.New(identity.Dependencies{Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: flowStore, Work: work, Passwords: passwordStub{}, EmailPreparer: f.mail, GitHub: githubStub{}}, "https://example.com", 30*time.Minute, 24*time.Hour)
					if e != nil {
						t.Fatal(e)
					}
					return s
				}
				broken := newService(failingIdentityWork{assembly.NewIdentityWork(f.db, nil)})
				begin := func(s *identity.Service) identity.CompleteGitHubCommand {
					link, browser, e := s.BeginGitHub(f.ctx, identity.BeginGitHubCommand{Intent: "link", UserID: old.User.ID, SessionID: old.Session.ID, AuthTime: old.Session.AuthTime})
					if e != nil {
						t.Fatal(e)
					}
					u, e := url.Parse(link)
					if e != nil {
						t.Fatal(e)
					}
					return identity.CompleteGitHubCommand{Code: "test-code", State: u.Query().Get("state"), Browser: browser, Cookie: old.SessionToken}
				}
				cmd := begin(broken)
				if _, e := broken.CompleteGitHub(f.ctx, cmd); !errors.Is(e, identity.ErrUnavailable) {
					t.Fatal(e)
				}
				current, e := f.ids.Account(f.ctx, old.User.ID, false)
				if e != nil || current.Snapshot().GitHubSubject != "" || current.Snapshot().SecurityVersion != 1 {
					t.Fatal("binding partially committed", e)
				}
				if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); e != nil {
					t.Fatal("binding failure lost old session", e)
				}
				if _, e := broken.CompleteGitHub(f.ctx, cmd); !errors.Is(e, identity.ErrInvalidToken) {
					t.Fatal("OAuth flow replayed", e)
				}
				good := newService(assembly.NewIdentityWork(f.db, nil))
				next, e := good.CompleteGitHub(f.ctx, begin(good))
				if e != nil {
					t.Fatal(e)
				}
				if _, _, e := good.Authenticate(f.ctx, old.SessionToken); !errors.Is(e, identity.ErrInvalidToken) {
					t.Fatal(e)
				}
				if _, _, e := good.Authenticate(f.ctx, next.SessionToken); e != nil {
					t.Fatal(e)
				}
			})
		}
	}
}

func TestMigrationRejectsInvalidLegacyOwnership(t *testing.T) {
	db, ctx := testDatabaseThrough(t, false)
	if e := db.Exec("INSERT INTO organizations(id,name,created_at,updated_at) VALUES(?,?,clock_timestamp(),clock_timestamp())", "00000000-0000-4000-8000-000000000001", "Invalid").Error; e != nil {
		t.Fatal(e)
	}
	body, e := os.ReadFile("../../../sql/migrations/organizations/005_ddd_boundaries.sql")
	if e != nil {
		t.Fatal(e)
	}
	e = db.WithContext(ctx).Exec(string(body)).Error
	if e == nil || !strings.Contains(e.Error(), "invalid organization ownership state") {
		t.Fatal("invalid ownership migration accepted", e)
	}
	var count int64
	if e := db.Raw("SELECT count(*) FROM information_schema.columns WHERE table_schema=current_schema() AND table_name='organizations' AND column_name='version'").Scan(&count).Error; e != nil || count != 0 {
		t.Fatal("failed migration partially applied", e)
	}
}

type noMailProvider struct{ githubStub }

func (noMailProvider) Exchange(context.Context, string, string, string) (identity.GitHubProfile, error) {
	return identity.GitHubProfile{Subject: "opaque-subject", Name: "读者"}, nil
}

func TestReaderFederationAndLoginProtection(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			cache := ephemeral.NewMemory(200)
			defer cache.Close()
			settings := &identity.AccessConfig{Key: make([]byte, 32), RegistrationOpen: func(context.Context) (bool, error) { return true, nil }, Client: func(string, identity.Channel) identity.GitHubProvider { return noMailProvider{} }}
			s, e := identity.New(identity.Dependencies{Accounts: f.ids, Profiles: f.ids, Sessions: f.ids, Tokens: f.ids, Security: f.ids, State: cache, Flows: idinfra.NewStore(f.db, cache), Access: settings, Work: assembly.NewIdentityWork(f.db, nil), Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
			check := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			check(e)
			cfg, e := s.AuthSettings(f.ctx)
			check(e)
			for key := range cfg.Channels {
				cfg.Channels[key] = identity.Channel{Enabled: true, ClientID: "app", Secret: "sample"}
			}
			_, e = s.SaveAuth(f.ctx, cfg)
			check(e)
			cfg, e = s.AuthSettings(f.ctx)
			check(e)
			if cfg.Channels["qq"].Secret != "" || !cfg.Channels["qq"].HasSecret {
				t.Fatal("secret response")
			}
			begin := func(provider string) identity.CompleteGitHubCommand {
				link, browser, e := s.BeginOAuth(f.ctx, provider, identity.OAuthLogin, identity.Session{})
				check(e)
				u, e := url.Parse(link)
				check(e)
				return identity.CompleteGitHubCommand{State: u.Query().Get("state"), Browser: browser, Code: "sample"}
			}
			var reader identity.AuthenticationResult
			for name := range cfg.Channels {
				cmd := begin(name)
				r, _, e := s.CompleteOAuth(f.ctx, name, cmd)
				check(e)
				if r.User.Email != "" || r.User.Username == "" {
					t.Fatal("missing optional-email reader")
				}
				if _, _, e = s.CompleteOAuth(f.ctx, name, cmd); !errors.Is(e, identity.ErrInvalidToken) {
					t.Fatal("replayed callback", e)
				}
				again, _, e := s.CompleteOAuth(f.ctx, name, begin(name))
				check(e)
				if r.User.ID != again.User.ID {
					t.Fatal("duplicate account")
				}
				if name == "qq" {
					reader = r
				}
			}
			c := cfg.Channels["qq"]
			c.Enabled = false
			cfg.Channels["qq"] = c
			num, e := s.SaveAuth(f.ctx, cfg)
			check(e)
			if num != 1 {
				t.Fatalf("affected %d", num)
			}
			if _, e = s.Unbind(f.ctx, reader.Session, "qq"); !errors.Is(e, identity.ErrConflict) {
				t.Fatal("removed only credential", e)
			}
			owner := string(f.account(t, "admin@example.com").Snapshot().ID)
			link, e := s.ManageReader(f.ctx, owner, reader.User.ID, "reset-password", identity.ReaderEdit{})
			check(e)
			check(s.ResetPassword(f.ctx, identity.ResetPasswordCommand{Token: strings.Split(link, "token=")[1], Password: "Valid-passphrase#2026"}))
			_, e = s.SaveAuth(f.ctx, cfg)
			check(e)
			if _, _, e = s.BeginOAuth(f.ctx, "qq", identity.OAuthLogin, identity.Session{}); !errors.Is(e, identity.ErrUnavailable) {
				t.Fatal("disabled channel available")
			}
			p := identity.DefaultPolicy()
			p.Pair = 2
			p.Account = 4
			p.IPs = 2
			check(s.SavePolicy(f.ctx, p))
			login := func(ip, pass string) error {
				_, e := s.Login(f.ctx, identity.LoginCommand{Source: identity.Source{IP: ip}, Identifier: reader.User.Username, Password: pass})
				return e
			}
			var limited *identity.Throttled
			for _, ip := range []string{"192.0.2.1", "192.0.2.2"} {
				if !errors.Is(login(ip, "wrong"), identity.ErrInvalidCredentials) {
					t.Fatal("first failure")
				}
				if !errors.As(login(ip, "wrong"), &limited) {
					t.Fatal("missing pair lock")
				}
			}
			if !errors.As(login("192.0.2.3", "Valid-passphrase#2026"), &limited) {
				t.Fatal("missing account lock")
			}
			check(s.Unlock(f.ctx, owner, identity.Source{IP: "192.0.2.4"}, "", reader.User.ID))
			check(login("192.0.2.1", "Valid-passphrase#2026"))
			check(s.Ban(f.ctx, owner, identity.Source{IP: "192.0.2.4"}, "192.0.2.5", "test", 15))
			if _, e = s.RequestLimit(f.ctx, "192.0.2.5", "blog-comment", 15); !errors.As(e, &limited) {
				t.Fatal("manual ban missing", e)
			}
		})
	}
}

func TestReaderVerificationAndReset(t *testing.T) {
	for _, db := range []string{"sqlite", "postgres"} {
		t.Run(db, func(t *testing.T) {
			f := organizationFixture(t, db)
			check := func(e error) {
				t.Helper()
				if e != nil {
					t.Fatal(e)
				}
			}
			m := &ninfra.MailManager{DB: f.db, Key: make([]byte, 32), Timeout: time.Second}
			cfg := notification.MailSettings{Enabled: true, Verify: true, Recovery: true, Host: "mail.example.org", Port: 587, Username: "noreply", Password: "smtp-credential", From: "noreply@example.org"}
			check(m.Save(f.ctx, cfg))
			view, e := m.Settings(f.ctx)
			check(e)
			if !view.HasPassword || view.Password != "" {
				t.Fatal("incorrect password redaction")
			}
			check(m.Save(f.ctx, view))
			if e = m.Save(f.ctx, view); e == nil {
				t.Fatal("stale write")
			}
			s, e := identity.New(identity.Dependencies{Accounts: f.ids, Profiles: f.ids, Sessions: f.ids, Tokens: f.ids, Security: f.ids, Flows: f.ids, Access: &identity.AccessConfig{Mail: m, RegistrationOpen: func(context.Context) (bool, error) { return true, nil }}, Work: assembly.NewIdentityWork(f.db, nil), Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
			check(e)
			owner := string(f.account(t, idomain.BootstrapEmail).Snapshot().ID)
			check(s.VerifyAddress(f.ctx, owner, "real-owner@example.org", "", ""))
			verify := f.mail.token(t)
			if e = s.ConfirmAddress(f.ctx, verify, "", ""); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("missing user accepted", e)
			}
			check(s.ConfirmAddress(f.ctx, verify, owner, ""))
			saved, e := f.ids.AccountByEmail(f.ctx, "real-owner@example.org")
			check(e)
			if saved.Snapshot().VerifiedAt == nil || string(saved.Snapshot().ID) != owner {
				t.Fatal("owner address not verified")
			}
			const email = "new-reader@example.org"
			const pass = "Secret-1234-demo"
			check(s.VerifyAddress(f.ctx, "", email, "new-reader", pass))
			if _, e = f.ids.AccountByEmail(f.ctx, email); !errors.Is(e, identity.ErrNotFound) {
				t.Fatal("account created before verification")
			}
			token := f.mail.token(t)
			if e = s.ConfirmAddress(f.ctx, token, "", "wrong"); !errors.Is(e, identity.ErrInvalidCredentials) {
				t.Fatal("invalid confirmation accepted")
			}
			check(s.ConfirmAddress(f.ctx, token, "", pass))
			if e = s.ConfirmAddress(f.ctx, token, "", pass); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("verification reused", e)
			}
			u, e := s.Login(f.ctx, identity.LoginCommand{Identifier: email, Password: pass})
			check(e)
			if u.User.EmailVerifiedAt == nil {
				t.Fatal("missing verification")
			}
			check(s.RequestPasswordReset(f.ctx, email))
			check(s.ResetPassword(f.ctx, identity.ResetPasswordCommand{Token: f.mail.token(t), Password: "Changed-pass#2026"}))
			if _, _, e = s.Authenticate(f.ctx, u.SessionToken); e == nil {
				t.Fatal("old session survived reset")
			}
		})
	}
}
