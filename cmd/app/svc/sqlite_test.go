package svc

import (
	"context"
	"errors"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
)

func TestSQLiteMaintenanceCoversServiceLifetimeAndStartupFailure(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "guarded.db")
	cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "bytes")
	service, err := NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })
	if lease, err := database.AcquireSQLiteMaintenance(cfg.Database.Path, true); !errors.Is(err, database.ErrSQLiteMaintenanceBusy) {
		if lease != nil {
			_ = lease.Close()
		}
		t.Fatal("live service did not exclude maintenance", err)
	}
	if err = service.Close(); err != nil {
		t.Fatal(err)
	}
	lease, err := database.AcquireSQLiteMaintenance(cfg.Database.Path, true)
	if err != nil {
		t.Fatal("closed service retained its lock", err)
	}
	if other, err := NewServiceContext(context.Background(), cfg); !errors.Is(err, database.ErrSQLiteMaintenanceBusy) {
		if other != nil {
			_ = other.Close()
		}
		t.Fatal("service started during maintenance", err)
	}
	if err = lease.Close(); err != nil {
		t.Fatal(err)
	}
	badRoot := filepath.Join(t.TempDir(), "not-a-directory")
	if err = os.WriteFile(badRoot, []byte("not a byte store"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg.Media.LocalRoot = badRoot
	if other, err := NewServiceContext(context.Background(), cfg); err == nil {
		_ = other.Close()
		t.Fatal("invalid byte backend initialized")
	}
	lease, err = database.AcquireSQLiteMaintenance(cfg.Database.Path, true)
	if err != nil {
		t.Fatal("failed startup retained maintenance guard", err)
	}
	if err = lease.Close(); err != nil {
		t.Fatal(err)
	}
}

func sqliteService(t *testing.T) *ServiceContext {
	t.Helper()
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "core.db")
	service, err := NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.Close(); err != nil {
			t.Error(err)
		}
	})
	return service
}

// TestSQLiteDefaultWorkflow exercises real persistence, authorization, rollback and lease transitions without middleware services.
// TestSQLiteDefaultWorkflow 在无中间件服务时验证真实持久化、授权、回滚与租约转换。
func TestSQLiteDefaultWorkflow(t *testing.T) {
	service := sqliteService(t)
	ctx := context.Background()
	if err := service.CheckReady(ctx); err != nil {
		t.Fatal(err)
	}
	in := identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}
	in.OrganizationName = ""
	if _, err := service.Identity.InitializeOwner(ctx, in); err == nil {
		t.Fatal("invalid organization initialized")
	}
	var count int64
	if err := service.DB.Raw("SELECT COUNT(*) FROM users").Scan(&count).Error; err != nil || count != 0 {
		t.Fatal("failed initialization retained account", count, err)
	}
	in.OrganizationName = "Blog"
	result, err := service.Identity.InitializeOwner(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Identity.InitializeOwner(ctx, in); !errors.Is(err, identity.ErrConflict) {
		t.Fatal("reinitialization accepted", err)
	}
	auth, err := service.Identity.Login(ctx, identity.LoginCommand{Identifier: in.Email, Password: in.Password})
	if err != nil {
		t.Fatal(err)
	}
	user, session, err := service.Identity.Authenticate(ctx, auth.SessionToken)
	if err != nil || user.ID != result.UserID || session.ID != auth.Session.ID {
		t.Fatal(user, err)
	}
	organizations, err := service.Organization.List(ctx, result.UserID)
	if err != nil || len(organizations) != 1 || organizations[0].Role != "owner" {
		t.Fatal(organizations, err)
	}
	if err = service.Identity.Register(ctx, "new@example.com"); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatal("disabled mail accepted registration", err)
	}
	if err := service.Identity.ResendVerification(ctx, "new@example.com"); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatal("disabled mail accepted verification resend", err)
	}
	if err := service.Identity.RequestPasswordReset(ctx, in.Email); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatal("disabled mail accepted password reset", err)
	}
	for _, table := range []string{"action_tokens", "organization_invitations", "email_outbox"} {
		var count int64
		if err := service.DB.Table(table).Count(&count).Error; err != nil || count != 0 {
			t.Fatal("disabled mail retained business state", table, count, err)
		}
	}
	// SQLite clock and claim fencing must work even when email delivery is disabled.
	// 即使邮件投递关闭，SQLite 时钟与认领代次保护也必须正确工作。
	store := notification.NewStore(service.DB)
	now := time.Now().UTC()
	id := "aaaaaaaa-aaaa-4aaa-aaaa-aaaaaaaaaaaa"
	if err := store.Enqueue(ctx, notificationapp.PreparedEmail{ID: id, Recipient: "owner@example.com", Subject: "Test", Ciphertext: "encrypted", AvailableAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	claimed, err := store.Claim(ctx)
	if err != nil || claimed == nil || claimed.ID != id {
		t.Fatal(claimed, err)
	}
	if err = store.Complete(ctx, id, claimed.Attempts+1); err == nil {
		t.Fatal("stale attempt completed")
	}
	if err = store.Complete(ctx, id, claimed.Attempts); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Stats(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestSQLiteConcurrentInitialization(t *testing.T) {
	service := sqliteService(t)
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, email := range []string{"first@example.com", "second@example.com"} {
		group.Go(func() {
			_, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Username: "Owner", Email: email, Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
			results <- err
		})
	}
	group.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, identity.ErrConflict) {
			t.Fatal(err)
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
}

func TestSQLiteSnapshotRestoresIdentityAndMigrationGuards(t *testing.T) {
	service := sqliteService(t)
	ctx := context.Background()
	in := identity.InitializeCommand{Username: "Owner", Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}
	initialized, err := service.Identity.InitializeOwner(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.Identity.Login(ctx, identity.LoginCommand{Identifier: in.Email, Password: in.Password})
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "restored.db")
	article, err := service.Content.Create(ctx, content.ArticleCommand{ActorID: initialized.UserID, OrganizationID: initialized.OrganizationID, Title: "Saved", Slug: "saved", Body: "Published snapshot", Visibility: "private"})
	if err != nil {
		t.Fatal(err)
	}
	if err := service.Content.Publish(ctx, content.PublishCommand{ActorID: initialized.UserID, OrganizationID: initialized.OrganizationID, ID: article.ID, ExpectedRevision: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Content.Revise(ctx, content.ArticleCommand{ActorID: initialized.UserID, OrganizationID: initialized.OrganizationID, ID: article.ID, ExpectedRevision: 1, Title: "Draft", Slug: "saved", Body: "Unpublished changes", Visibility: "private"}); err != nil {
		t.Fatal(err)
	}
	if err = sqlitemigrations.Backup(ctx, service.SQL, destination); err != nil {
		t.Fatal(err)
	}
	if err = sqlitemigrations.Backup(ctx, service.SQL, destination); err == nil {
		t.Fatal("backup overwrote an existing snapshot")
	}
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = destination
	restored, err := NewServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	user, _, err := restored.Identity.Authenticate(ctx, auth.SessionToken)
	if err != nil || user.ID != initialized.UserID {
		t.Fatal(user, err)
	}
	organizations, err := restored.Organization.List(ctx, user.ID)
	if err != nil || len(organizations) != 1 || organizations[0].ID != initialized.OrganizationID {
		t.Fatal(organizations, err)
	}
	post, err := restored.Content.PublishedBySlug(ctx, "saved")
	if err != nil || post.Body != "Published snapshot" || post.Revision != 1 {
		t.Fatal("restored publication changed", post, err)
	}
	draft, err := restored.Content.Get(ctx, content.ArticleQuery{ActorID: initialized.UserID, OrganizationID: initialized.OrganizationID, ID: article.ID})
	if err != nil || draft.Body != "Unpublished changes" || draft.Revision != 2 {
		t.Fatal("draft was not restored", draft, err)
	}
	if _, err = restored.SQL.ExecContext(ctx, "UPDATE schema_migrations SET checksum='changed'"); err != nil {
		t.Fatal(err)
	}
	if err = sqlitemigrations.Apply(ctx, restored.SQL); err == nil {
		t.Fatal("migration drift accepted")
	}
}

// TestSQLiteMigrationFailureRollsBackAllFiles fails the second real migration after the first has executed.
// TestSQLiteMigrationFailureRollsBackAllFiles 在第一份真实迁移执行后使第二份失败，验证整体回滚。
func TestSQLiteMigrationFailureRollsBackAllFiles(t *testing.T) {
	ctx := context.Background()
	_, pool, err := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "migration.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := pool.Exec("CREATE TABLE content_site (sentinel text); INSERT INTO content_site VALUES ('original')"); err != nil {
		t.Fatal(err)
	}
	if err := sqlitemigrations.Apply(ctx, pool); err == nil {
		t.Fatal("conflicting migration accepted")
	}
	var count int
	if err := pool.QueryRow("SELECT count(*) FROM sqlite_schema WHERE name IN ('users','content_articles','schema_migrations')").Scan(&count); err != nil || count != 0 {
		t.Fatal("migration partially committed", count, err)
	}
	var sentinel string
	if err := pool.QueryRow("SELECT sentinel FROM content_site").Scan(&sentinel); err != nil || sentinel != "original" {
		t.Fatal("existing data changed", sentinel, err)
	}
	if _, err := pool.Exec("DROP TABLE content_site"); err != nil {
		t.Fatal(err)
	}
	if err := sqlitemigrations.Apply(ctx, pool); err != nil {
		t.Fatal("retry failed", err)
	}
	if err := sqlitemigrations.Apply(ctx, pool); err != nil {
		t.Fatal("reapplication failed", err)
	}
}

func TestSQLiteBackupFailureCleansOnlyNewDestination(t *testing.T) {
	service := sqliteService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	destination := filepath.Join(t.TempDir(), "failed.db")
	if err := sqlitemigrations.Backup(ctx, service.SQL, destination); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := os.Stat(destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("failed backup retained a file", err)
	}
	if err := os.WriteFile(destination, []byte("existing"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := sqlitemigrations.Backup(context.Background(), service.SQL, destination); err == nil {
		t.Fatal("existing destination overwritten")
	}
	body, err := os.ReadFile(destination)
	if err != nil || string(body) != "existing" {
		t.Fatal("existing destination changed", err)
	}
}

func TestSQLitePrimaryIdentityMigrationRejectsInvalidLegacyRows(t *testing.T) {
	service := sqliteService(t)
	ctx := context.Background()
	var triggers []string
	if err := service.DB.Raw("SELECT name FROM sqlite_schema WHERE type='trigger'").Scan(&triggers).Error; err != nil {
		t.Fatal(err)
	}
	for _, name := range triggers {
		if _, err := service.SQL.ExecContext(ctx, "DROP TRIGGER "+name); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.SQL.ExecContext(ctx, "DELETE FROM schema_migrations WHERE name='003_primary_identity.sql'"); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SQL.ExecContext(ctx, "INSERT INTO audit_events(id,action,result,created_at) VALUES(NULL,'legacy','success',?)", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if err := sqlitemigrations.Apply(ctx, service.SQL); err == nil {
		t.Fatal("invalid legacy identity accepted")
	}
	var count int
	if err := service.SQL.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations WHERE name='003_primary_identity.sql'").Scan(&count); err != nil || count != 0 {
		t.Fatal("failed migration recorded", count, err)
	}
	if _, err := service.SQL.ExecContext(ctx, "DELETE FROM audit_events WHERE id IS NULL"); err != nil {
		t.Fatal(err)
	}
	if err := sqlitemigrations.Apply(ctx, service.SQL); err != nil {
		t.Fatal("repair and retry failed", err)
	}
	if _, err := service.SQL.ExecContext(ctx, "INSERT INTO audit_events(id,action,result,created_at) VALUES(NULL,'probe','success',?)", time.Now().UTC()); err == nil {
		t.Fatal("null insert accepted after migration")
	}
	if _, err := service.SQL.ExecContext(ctx, "INSERT INTO audit_events(id,action,result,created_at) VALUES('existing','probe','success',?)", time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if _, err := service.SQL.ExecContext(ctx, "UPDATE audit_events SET id=NULL WHERE id='existing'"); err == nil {
		t.Fatal("null update accepted after migration")
	}
}

func TestSQLiteStartupFailureReleasesDatabase(t *testing.T) {
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Database.Path = filepath.Join(t.TempDir(), "invalid.db")
	service, err := NewServiceContext(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.SQL.Exec("UPDATE schema_migrations SET checksum='invalid'"); err != nil {
		t.Fatal(err)
	}
	if err := service.Close(); err != nil {
		t.Fatal(err)
	}
	failed, err := NewServiceContext(context.Background(), cfg)
	if err == nil || failed != nil {
		t.Fatal("drifted database started", err)
	}
	if err := os.Remove(cfg.Database.Path); err != nil {
		t.Fatal("failed startup retained file handle", err)
	}
}

func TestLocalAIKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "site.db.ai-key")
	var wg sync.WaitGroup
	keys := make([]string, 8)
	for i := range keys {
		wg.Go(func() {
			key, err := localAIKey(path)
			if err != nil {
				t.Error(err)
				return
			}
			keys[i] = key
		})
	}
	wg.Wait()
	persisted, err := localAIKey(path)
	if err != nil || len(persisted) != 44 {
		t.Fatal("AI key did not persist", err)
	}
	for _, key := range keys {
		if key != persisted {
			t.Fatal("concurrent startup used different keys")
		}
	}
	if err := os.WriteFile(path, []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := localAIKey(path); err == nil {
		t.Fatal("invalid key silently replaced")
	}
}

func TestAIKeyConfiguration(t *testing.T) {
	cfg := config.DatabaseConfig{Driver: "sqlite", Path: filepath.Join(t.TempDir(), "site.db")}
	var s ServiceContext
	t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "bad")
	s.configureAgent(cfg)
	if _, err := os.Stat(cfg.Path + ".ai-key"); !os.IsNotExist(err) {
		t.Fatal("unexpected local key for explicit configuration")
	}
	t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "")
	service := sqliteService(t)
	view, err := service.AI.Config(t.Context())
	if err != nil || !view.Ready {
		t.Fatal("default AI provider not ready", err)
	}
}
