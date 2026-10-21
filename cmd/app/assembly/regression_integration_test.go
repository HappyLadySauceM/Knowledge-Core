package assembly_test

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"gorm.io/gorm"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	idomain "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	idinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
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

type failMembers struct {
	organization.MembershipRepository
}

func (failMembers) InsertMembership(context.Context, orgdomain.Membership) error {
	return errors.New("injected membership failure")
}

type memberFailureWork struct{ organization.UnitOfWork }

func (w memberFailureWork) Within(ctx context.Context, fn func(organization.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx organization.Transaction) error { tx.Memberships = failMembers{tx.Memberships}; return fn(tx) })
}
func TestInvitationMemberWriteFailurePreservesConsumption(t *testing.T) {
	f := newFixture(t)
	owner := f.account(t, "owner@example.com")
	invitee := f.account(t, "invitee@example.com")
	o, e := f.organization.Create(f.ctx, organization.CreateCommand{UserID: string(owner.Snapshot().ID), Name: "Example"})
	if e != nil {
		t.Fatal(e)
	}
	if e := f.organization.Invite(f.ctx, organization.InviteCommand{ActorID: string(owner.Snapshot().ID), OrganizationID: o.ID, Email: string(invitee.Snapshot().Email), Role: "member"}); e != nil {
		t.Fatal(e)
	}
	raw := f.mail.token(t)
	s, e := organization.New(organization.Dependencies{Work: memberFailureWork{assembly.NewOrganizationWork(f.db, nil)}, Queries: f.orgs, Invitations: f.orgs, Directory: f.ids, EmailPreparer: f.mail}, "https://example.com")
	if e != nil {
		t.Fatal(e)
	}
	cmd := organization.AcceptCommand{UserID: string(invitee.Snapshot().ID), Token: raw}
	if e := s.Accept(f.ctx, cmd); !errors.Is(e, organization.ErrUnavailable) {
		t.Fatal(e)
	}
	i, e := f.orgs.InvitationByDigest(f.ctx, digest(raw), organization.NoLock)
	if e != nil || i.Snapshot().AcceptedAt != nil {
		t.Fatal("invitation consumed after failed member write", e)
	}
	if e := f.organization.Accept(f.ctx, cmd); e != nil {
		t.Fatal("retry after failed member write rejected", e)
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

func TestMembershipDepartmentBatchWriteAndRollback(t *testing.T) {
	f := newFixture(t)
	account := f.account(t, "bulk-owner@example.com")
	user := string(account.Snapshot().ID)
	org, err := f.organization.Create(f.ctx, organization.CreateCommand{UserID: user, Name: "Bulk"})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, 3)
	for _, name := range []string{"A", "B", "C"} {
		if err := f.organization.CreateDepartment(f.ctx, organization.DepartmentCommand{ActorID: user, OrganizationID: org.ID, Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	departments, err := f.organization.Departments(f.ctx, organization.OrganizationQuery{UserID: user, OrganizationID: org.ID})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range departments {
		ids = append(ids, d.ID)
	}
	member, err := f.orgs.MemberByUser(f.ctx, org.ID, user, organization.NoLock)
	if err != nil {
		t.Fatal(err)
	}
	insertCalls := 0
	if err := f.db.Callback().Create().Before("gorm:create").Register("test:count-links", func(tx *gorm.DB) {
		if tx.Statement.Table == "membership_departments" {
			insertCalls++
		}
	}); err != nil {
		t.Fatal(err)
	}
	assign := organization.AssignDepartmentsCommand{ActorID: user, OrganizationID: org.ID, MembershipID: string(member.Snapshot().ID), DepartmentIDs: ids, PrimaryDepartmentID: ids[1]}
	if err := f.organization.SetMemberDepartments(f.ctx, assign); err != nil {
		t.Fatal(err)
	}
	if insertCalls != 1 {
		t.Fatalf("association inserts=%d want one", insertCalls)
	}
	after, err := f.orgs.MemberByUser(f.ctx, org.ID, user, organization.NoLock)
	if err != nil || len(after.Snapshot().DepartmentIDs) != 3 || string(after.Snapshot().PrimaryDepartmentID) != ids[1] {
		t.Fatal("batch lost primary department", err)
	}
	if err := f.db.Callback().Create().Before("gorm:create").Register("test:fail-links", func(tx *gorm.DB) {
		if tx.Statement.Table == "membership_departments" {
			tx.AddError(errors.New("injected association failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	assign.DepartmentIDs = ids[:1]
	assign.PrimaryDepartmentID = ids[0]
	if err := f.organization.SetMemberDepartments(f.ctx, assign); !errors.Is(err, organization.ErrUnavailable) {
		t.Fatal("injected failure escaped", err)
	}
	restored, err := f.orgs.MemberByUser(f.ctx, org.ID, user, organization.NoLock)
	if err != nil || restored.Snapshot().Version != after.Snapshot().Version || len(restored.Snapshot().DepartmentIDs) != 3 || restored.Snapshot().PrimaryDepartmentID != after.Snapshot().PrimaryDepartmentID {
		t.Fatal("association failure did not roll back", err)
	}
	if err := f.db.Callback().Create().Remove("test:fail-links"); err != nil {
		t.Fatal(err)
	}
	insertCalls = 0
	assign.DepartmentIDs = []string{}
	assign.PrimaryDepartmentID = ""
	if err := f.organization.SetMemberDepartments(f.ctx, assign); err != nil {
		t.Fatal(err)
	}
	if insertCalls != 0 {
		t.Fatal("empty collection inserted associations")
	}
	restored, err = f.orgs.MemberByUser(f.ctx, org.ID, user, organization.NoLock)
	if err != nil || len(restored.Snapshot().DepartmentIDs) != 0 || restored.Snapshot().PrimaryDepartmentID != "" {
		t.Fatal("associations not cleared", err)
	}
}

func TestInvitationAcceptAuditFailureRollsBack(t *testing.T) {
	f := newFixture(t)
	owner := f.account(t, "audit-owner@example.com")
	invitee := f.account(t, "audit-invitee@example.com")
	org, err := f.organization.Create(f.ctx, organization.CreateCommand{UserID: string(owner.Snapshot().ID), Name: "Audit"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.organization.Invite(f.ctx, organization.InviteCommand{ActorID: string(owner.Snapshot().ID), OrganizationID: org.ID, Email: string(invitee.Snapshot().Email), Role: "member"}); err != nil {
		t.Fatal(err)
	}
	raw := f.mail.token(t)
	broken, err := organization.New(organization.Dependencies{Work: failingOrganizationWork{assembly.NewOrganizationWork(f.db, nil)}, Queries: f.orgs, Invitations: f.orgs, Directory: f.ids, EmailPreparer: f.mail}, "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	command := organization.AcceptCommand{UserID: string(invitee.Snapshot().ID), Token: raw}
	if err := broken.Accept(f.ctx, command); !errors.Is(err, organization.ErrUnavailable) {
		t.Fatal(err)
	}
	invitation, err := f.orgs.InvitationByDigest(f.ctx, digest(raw), organization.NoLock)
	if err != nil || invitation.Snapshot().AcceptedAt != nil {
		t.Fatal("audit failure consumed invitation", err)
	}
	if _, err := f.orgs.MemberByUser(f.ctx, org.ID, command.UserID, organization.NoLock); !errors.Is(err, organization.ErrNotFound) {
		t.Fatal("audit failure created member", err)
	}
	if err := f.organization.Accept(f.ctx, command); err != nil {
		t.Fatal("rolled-back invitation cannot be retried", err)
	}
}
func TestInvitationAcceptAndRevokeHaveOneWinner(t *testing.T) {
	f := newFixture(t)
	owner := f.account(t, "race-owner@example.com")
	invitee := f.account(t, "race-invitee@example.com")
	org, err := f.organization.Create(f.ctx, organization.CreateCommand{UserID: string(owner.Snapshot().ID), Name: "Race"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.organization.Invite(f.ctx, organization.InviteCommand{ActorID: string(owner.Snapshot().ID), OrganizationID: org.ID, Email: string(invitee.Snapshot().Email), Role: "member"}); err != nil {
		t.Fatal(err)
	}
	raw := f.mail.token(t)
	invitation, err := f.orgs.InvitationByDigest(f.ctx, digest(raw), organization.NoLock)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		results <- f.organization.Accept(f.ctx, organization.AcceptCommand{UserID: string(invitee.Snapshot().ID), Token: raw})
	}()
	go func() {
		<-start
		results <- f.organization.RevokeInvitation(f.ctx, organization.RevokeInvitationCommand{ActorID: string(owner.Snapshot().ID), OrganizationID: org.ID, InvitationID: string(invitation.Snapshot().ID)})
	}()
	close(start)
	winners := 0
	for range 2 {
		select {
		case err := <-results:
			if err == nil {
				winners++
			} else if !errors.Is(err, organization.ErrConflict) {
				t.Fatal(err)
			}
		case <-f.ctx.Done():
			t.Fatal("invitation race exceeded deadline")
		}
	}
	if winners != 1 {
		t.Fatalf("accept/revoke winners=%d", winners)
	}
	after, err := f.orgs.InvitationByDigest(f.ctx, digest(raw), organization.NoLock)
	if err != nil {
		t.Fatal(err)
	}
	_, memberErr := f.orgs.MemberByUser(f.ctx, org.ID, string(invitee.Snapshot().ID), organization.NoLock)
	if after.Snapshot().AcceptedAt != nil {
		if after.Snapshot().RevokedAt != nil || memberErr != nil {
			t.Fatal("accepted state inconsistent", memberErr)
		}
	} else if after.Snapshot().RevokedAt == nil || !errors.Is(memberErr, organization.ErrNotFound) {
		t.Fatal("revoked state inconsistent", memberErr)
	}
}
