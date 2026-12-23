package assembly_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idomain "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"

	orgcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"

	orginfra "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// testDatabase applies every real migration to an isolated disposable schema.
// testDatabase 将全部真实迁移应用到隔离的临时 schema。
func testDatabase(t *testing.T) (*gorm.DB, context.Context) {
	return testDatabaseThrough(t, true)
}

type failingInitializer struct{ orgcontracts.Initializer }

func (i failingInitializer) Initialize(ctx context.Context, in orgcontracts.InitializationCommand) (orgcontracts.InitialOrganization, error) {
	result, err := i.Initializer.Initialize(ctx, in)
	if err != nil {
		return result, err
	}
	return result, errors.New("injected failure after initial organization audit")
}

type failingInitializationWork struct{ identity.UnitOfWork }

func (w failingInitializationWork) Within(ctx context.Context, fn func(identity.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx identity.Transaction) error {
		tx.InitialOrganization = failingInitializer{tx.InitialOrganization}
		return fn(tx)
	})
}

func TestInitializationFailureRollsBackAccountOrganizationAndAudit(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			broken, err := identity.New(identity.Dependencies{Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: f.ids, Work: failingInitializationWork{assembly.NewIdentityWork(f.db, nil)}, Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			command := identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}
			result, err := broken.InitializeOwner(f.ctx, command)
			if err == nil || result.UserID != "" || result.OrganizationID != "" {
				t.Fatal("failed initialization returned success", err)
			}
			for _, table := range []string{"users", "password_credentials", "organizations", "memberships", "organization_topologies", "audit_events"} {
				var count int64
				if err := f.db.Table(table).Count(&count).Error; err != nil || count != 0 {
					t.Fatal("partial initialization retained", table, count, err)
				}
			}
			if _, err := f.identity.InitializeOwner(f.ctx, command); err != nil {
				t.Fatal("retry after rollback failed", err)
			}
		})
	}
}

func TestInitializationAcrossConnectionsHasOneOwner(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			peer := f
			if backend == "sqlite" {
				var path string
				if err := f.db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path).Error; err != nil {
					t.Fatal(err)
				}
				peer = newFixtureWithDatabase(t, openOrganizationSQLite(t, path), f.ctx)
			}
			type outcome struct {
				result identity.InitializationResult
				err    error
			}
			results := make(chan outcome, 2)
			start := make(chan struct{})
			var group sync.WaitGroup
			for index, service := range []*identity.Service{f.identity, peer.identity} {
				group.Go(func() {
					<-start
					result, err := service.InitializeOwner(f.ctx, identity.InitializeCommand{Username: "Owner", Email: []string{"one@example.com", "two@example.com"}[index], Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
					results <- outcome{result, err}
				})
			}
			close(start)
			group.Wait()
			close(results)
			winners := 0
			for result := range results {
				if result.err == nil {
					winners++
				} else if !errors.Is(result.err, identity.ErrConflict) || result.result.UserID != "" {
					t.Fatal("losing initialization result", result.err)
				}
			}
			if winners != 1 {
				t.Fatal("initialization winners", winners)
			}
			for _, table := range []string{"users", "password_credentials", "organizations", "memberships", "organization_topologies", "audit_events"} {
				var count int64
				if err := f.db.Table(table).Count(&count).Error; err != nil || count != 1 {
					t.Fatal("unexpected initialization state", table, count, err)
				}
			}
		})
	}
}
func TestDefaultOwnerAcrossConnectionsCreatesOnce(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			peer := f
			if backend == "sqlite" {
				var path string
				if err := f.db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path).Error; err != nil {
					t.Fatal(err)
				}
				peer = newFixtureWithDatabase(t, openOrganizationSQLite(t, path), f.ctx)
			}
			type outcome struct {
				created bool
				err     error
			}
			results := make(chan outcome, 2)
			start := make(chan struct{})
			for _, service := range []*identity.Service{f.identity, peer.identity} {
				go func() {
					<-start
					created, err := service.EnsureDefaultOwner(f.ctx)
					results <- outcome{created, err}
				}()
			}
			close(start)
			creators := 0
			for range 2 {
				select {
				case result := <-results:
					if result.err != nil {
						t.Fatal(result.err)
					}
					if result.created {
						creators++
					}
				case <-f.ctx.Done():
					t.Fatal(f.ctx.Err())
				}
			}
			if creators != 1 {
				t.Fatal("unexpected default owner creators", creators)
			}
			for _, table := range []string{"users", "password_credentials", "organizations", "memberships", "organization_topologies", "audit_events"} {
				var count int64
				if err := f.db.Table(table).Count(&count).Error; err != nil || count != 1 {
					t.Fatal("unexpected initialization state", table, count, err)
				}
			}
			if created, err := f.identity.EnsureDefaultOwner(f.ctx); created || err != nil {
				t.Fatal("default owner recreated", created, err)
			}
		})
	}
}

func testDatabaseThrough(t *testing.T, ddd bool) (*gorm.DB, context.Context) {
	t.Helper()
	dsn := os.Getenv("KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN to a disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	t.Cleanup(cancel)
	admin, e := pgx.Connect(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	var random [8]byte
	if _, e := rand.Read(random[:]); e != nil {
		t.Fatal(e)
	}
	schema := "kc_ddd_" + hex.EncodeToString(random[:])
	quoted := pgx.Identifier{schema}.Sanitize()
	if _, e := admin.Exec(ctx, "CREATE SCHEMA "+quoted); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		cleanup, c := context.WithTimeout(context.Background(), 10*time.Second)
		defer c()
		if _, e := admin.Exec(cleanup, "DROP SCHEMA "+quoted+" CASCADE"); e != nil {
			t.Error(e)
		}
		if e := admin.Close(cleanup); e != nil {
			t.Error(e)
		}
	})
	if _, e := admin.Exec(ctx, "SET search_path TO "+quoted); e != nil {
		t.Fatal(e)
	}
	var files []string
	e = filepath.WalkDir("../../../sql/migrations", func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if !d.IsDir() && strings.HasSuffix(path, ".sql") {
			files = append(files, path)
		}
		return nil
	})
	if e != nil {
		t.Fatal(e)
	}
	sort.Slice(files, func(i, j int) bool { return filepath.Base(files[i]) < filepath.Base(files[j]) })
	for _, path := range files {
		if !ddd && (strings.HasPrefix(filepath.Base(path), "005_") || strings.HasPrefix(filepath.Base(path), "006_")) {
			continue
		}
		body, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		tx, e := admin.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = tx.Exec(ctx, string(body)); e != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("migration %s: %v", path, e)
		}
		if e := tx.Commit(ctx); e != nil {
			t.Fatal(e)
		}
	}
	u, e := url.Parse(dsn)
	if e != nil {
		t.Fatal(e)
	}
	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()
	db, e := gorm.Open(postgres.Open(u.String()), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if e != nil {
		t.Fatal(e)
	}
	pool, e := db.DB()
	if e != nil {
		t.Fatal(e)
	}
	pool.SetMaxOpenConns(16)
	t.Cleanup(func() {
		if e := pool.Close(); e != nil {
			t.Error(e)
		}
	})
	return db, ctx
}

type passwordStub struct{}

func (passwordStub) Hash(_ context.Context, value string) (string, error) {
	return "hashed:" + value, nil
}
func (passwordStub) Verify(_ context.Context, hash, value string) (bool, error) {
	return hash == "hashed:"+value, nil
}

type mailStub struct {
	mu       sync.Mutex
	commands []notification.EmailCommand
}

func (m *mailStub) Prepare(_ context.Context, c notification.EmailCommand) (notification.PreparedEmail, error) {
	m.mu.Lock()
	m.commands = append(m.commands, c)
	m.mu.Unlock()
	id, e := cryptoutil.NewID()
	if e != nil {
		return notification.PreparedEmail{}, e
	}
	ciphertext, e := cryptoutil.NewCrypto(make([]byte, 32)).Seal("test body")
	return notification.PreparedEmail{ID: id, Recipient: c.Recipient, Subject: "test", Ciphertext: ciphertext, AvailableAt: c.AvailableAt, ExpiresAt: c.ExpiresAt}, e
}
func (m *mailStub) token(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	u, e := url.Parse(m.commands[len(m.commands)-1].Variables["action_url"])
	if e != nil {
		t.Fatal(e)
	}
	return u.Query().Get("token")
}

type fixture struct {
	db       *gorm.DB
	ctx      context.Context
	ids      *idinfra.Store
	orgs     *orginfra.Store
	identity *identity.Service
	mail     *mailStub
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	db, ctx := testDatabase(t)
	return newFixtureWithDatabase(t, db, ctx)
}

func newFixtureWithDatabase(t *testing.T, db *gorm.DB, ctx context.Context) *fixture {
	t.Helper()
	ids := idinfra.NewStore(db, nil)
	orgs := orginfra.NewStore(db)
	mail := &mailStub{}
	id, e := identity.New(identity.Dependencies{Accounts: ids, Sessions: ids, Tokens: ids, Flows: ids, Work: assembly.NewIdentityWork(db, nil), Passwords: passwordStub{}, EmailPreparer: mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	return &fixture{db, ctx, ids, orgs, id, mail}
}
func (f *fixture) account(t *testing.T, email string) idomain.Account {
	t.Helper()
	id, e := cryptoutil.NewID()
	if e != nil {
		t.Fatal(e)
	}
	a, e := idomain.NewAccount(idomain.AccountID(id), idomain.Email(email), "", "Example", "hashed:original passphrase", "", "", false, time.Now())
	if e != nil {
		t.Fatal(e)
	}
	e = assembly.NewIdentityWork(f.db, nil).Within(f.ctx, func(tx identity.Transaction) error { return tx.Accounts.InsertAccount(f.ctx, a) })
	if e != nil {
		t.Fatal(e)
	}
	return a
}
func (f *fixture) login(t *testing.T, a idomain.Account) identity.AuthenticationResult {
	t.Helper()
	r, e := f.identity.Login(f.ctx, identity.LoginCommand{Identifier: string(a.Snapshot().Email), Password: "original passphrase"})
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func digest(value string) string { v := sha256.Sum256([]byte(value)); return hex.EncodeToString(v[:]) }

type failSessions struct{ identity.SessionRepository }

func (failSessions) InsertSession(context.Context, idomain.Session) error {
	return errors.New("injected session insertion failure")
}

type failingIdentityWork struct{ inner identity.UnitOfWork }

func (w failingIdentityWork) Within(ctx context.Context, fn func(identity.Transaction) error) error {
	return w.inner.Within(ctx, func(tx identity.Transaction) error { tx.Sessions = failSessions{tx.Sessions}; return fn(tx) })
}
func (f *fixture) failingIdentity(t *testing.T) *identity.Service {
	t.Helper()
	s, e := identity.New(identity.Dependencies{Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: f.ids, Work: failingIdentityWork{assembly.NewIdentityWork(f.db, nil)}, Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	return s
}

func TestPasswordChangeAndReauthenticationRollbackPreserveOldSession(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "user@example.com")
			old := f.login(t, a)
			broken := f.failingIdentity(t)
			if _, e := broken.ChangePassword(f.ctx, identity.ChangePasswordCommand{UserID: old.User.ID, CurrentPassword: "original passphrase", NewPassword: "new secure passphrase"}); !errors.Is(e, identity.ErrUnavailable) {
				t.Fatalf("expected injected failure, got %v", e)
			}
			restored, e := f.ids.Account(f.ctx, old.User.ID, false)
			if e != nil {
				t.Fatal(e)
			}
			if restored.Snapshot().PasswordHash != a.Snapshot().PasswordHash || restored.Snapshot().SecurityVersion != 1 {
				t.Fatal("partial password change committed")
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); e != nil {
				t.Fatal("old session lost after failure", e)
			}
			if _, e := broken.Reauthenticate(f.ctx, identity.ReauthenticateCommand{UserID: old.User.ID, SessionID: old.Session.ID, Password: "original passphrase"}); e == nil {
				t.Fatal("expected reauthentication failure")
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); e != nil {
				t.Fatal("old session revoked before replacement")
			}
			next, e := f.identity.ChangePassword(f.ctx, identity.ChangePasswordCommand{UserID: old.User.ID, CurrentPassword: "original passphrase", NewPassword: "new secure passphrase"})
			if e != nil {
				t.Fatal(e)
			}
			if _, _, e := f.identity.Authenticate(f.ctx, old.SessionToken); !errors.Is(e, identity.ErrInvalidToken) {
				t.Fatal("old session remained valid")
			}
			if _, _, e := f.identity.Authenticate(f.ctx, next.SessionToken); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestConcurrentSessionAdmissionAndTokenConsumption(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			a := f.account(t, "session@example.com")
			start := make(chan struct{})
			results := make(chan error, 12)
			for range 12 {
				go func() {
					<-start
					_, e := f.identity.Login(f.ctx, identity.LoginCommand{Identifier: string(a.Snapshot().Email), Password: "original passphrase"})
					results <- e
				}()
			}
			close(start)
			for range 12 {
				if e := <-results; e != nil {
					t.Fatal(e)
				}
			}
			sessions, e := f.identity.Sessions(f.ctx, string(a.Snapshot().ID))
			if e != nil || len(sessions) != 10 {
				t.Fatalf("session cap violated: %d %v", len(sessions), e)
			}
			if e := f.identity.Register(f.ctx, "new@example.com"); e != nil {
				t.Fatal(e)
			}
			raw := f.mail.token(t)
			results = make(chan error, 2)
			start = make(chan struct{})
			for range 2 {
				go func() {
					<-start
					_, e := f.identity.ConfirmRegistration(f.ctx, identity.ConfirmRegistrationCommand{Token: raw, Password: "secure registration phrase", DisplayName: "New"})
					results <- e
				}()
			}
			close(start)
			success := 0
			for range 2 {
				if e := <-results; e == nil {
					success++
				} else if !errors.Is(e, identity.ErrInvalidToken) {
					t.Fatal(e)
				}
			}
			if success != 1 {
				t.Fatalf("token consumed %d times", success)
			}
		})
	}
}

// TestRegistrationTokenAndEmailOutboxCommitAtomically replaces the old simplified-table regression.
// TestRegistrationTokenAndEmailOutboxCommitAtomically 使用真实迁移替代旧简化表回归验证。
func TestRegistrationTokenAndEmailOutboxCommitAtomically(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			id, e := cryptoutil.NewID()
			if e != nil {
				t.Fatal(e)
			}
			now := time.Now()
			mail, e := f.mail.Prepare(f.ctx, notification.EmailCommand{Recipient: "new@example.com", AvailableAt: now, ExpiresAt: now.Add(time.Hour)})
			if e != nil {
				t.Fatal(e)
			}
			token, e := idomain.RestoreToken(idomain.TokenState{ID: idomain.TokenID(id), Email: "new@example.com", Purpose: idomain.EmailVerification, Hash: idomain.Digest(digest("one")), ExpiresAt: now.Add(time.Hour).Unix()})
			if e != nil {
				t.Fatal(e)
			}
			work := assembly.NewIdentityWork(f.db, nil)
			if e := work.Within(f.ctx, func(tx identity.Transaction) error {
				if e := tx.Tokens.InsertToken(f.ctx, token); e != nil {
					return e
				}
				return tx.Emails.Enqueue(f.ctx, mail)
			}); e != nil {
				t.Fatal(e)
			}
			secondID, e := cryptoutil.NewID()
			if e != nil {
				t.Fatal(e)
			}
			v := token.Snapshot()
			v.ID = idomain.TokenID(secondID)
			v.Hash = idomain.Digest(digest("two"))
			second, e := idomain.RestoreToken(v)
			if e != nil {
				t.Fatal(e)
			}
			if e := work.Within(f.ctx, func(tx identity.Transaction) error {
				if e := tx.Tokens.InsertToken(f.ctx, second); e != nil {
					return e
				}
				return tx.Emails.Enqueue(f.ctx, mail)
			}); e == nil {
				t.Fatal("duplicate email committed")
			}
			var count int64
			if e := f.db.Table("action_tokens").Where("id=?", secondID).Count(&count).Error; e != nil || count != 0 {
				t.Fatal("token did not roll back", e)
			}
		})
	}
}
