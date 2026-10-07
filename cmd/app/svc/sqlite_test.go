package svc

import (
	"context"
	"errors"
	sqlitemigrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"path/filepath"
	"sync"
	"testing"
	"time"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	notificationapp "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
)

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
	in := identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}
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
	if _, err := service.Organization.Create(ctx, organization.CreateCommand{UserID: result.UserID, Name: "Second"}); err == nil {
		t.Fatal("second organization created")
	}
	if _, err = service.Identity.InitializeOwner(ctx, in); !errors.Is(err, identity.ErrConflict) {
		t.Fatal("reinitialization accepted", err)
	}
	auth, err := service.Identity.Login(ctx, identity.LoginCommand{Email: in.Email, Password: in.Password})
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
	if err = service.Organization.Rename(ctx, organization.RenameCommand{ActorID: result.UserID, OrganizationID: result.OrganizationID, Name: "Renamed"}); err != nil {
		t.Fatal(err)
	}
	members, total, err := service.Organization.Members(ctx, organization.MembersQuery{UserID: result.UserID, OrganizationID: result.OrganizationID})
	if err != nil || len(members) != 1 || total != 1 {
		t.Fatal(members, total, err)
	}
	if err = service.Identity.Register(ctx, "new@example.com"); !errors.Is(err, identity.ErrUnavailable) {
		t.Fatal("disabled mail accepted registration", err)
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
			_, err := service.Identity.InitializeOwner(context.Background(), identity.InitializeCommand{Email: email, Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"})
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
	in := identity.InitializeCommand{Email: "owner@example.com", Password: "Long!LocalOwner97", DisplayName: "Owner", OrganizationName: "Blog"}
	initialized, err := service.Identity.InitializeOwner(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	auth, err := service.Identity.Login(ctx, identity.LoginCommand{Email: in.Email, Password: in.Password})
	if err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(t.TempDir(), "restored.db")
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
	if _, err = restored.SQL.ExecContext(ctx, "UPDATE schema_migrations SET checksum='changed'"); err != nil {
		t.Fatal(err)
	}
	if err = sqlitemigrations.Apply(ctx, restored.SQL); err == nil {
		t.Fatal("migration drift accepted")
	}
}
