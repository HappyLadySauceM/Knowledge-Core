package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestInvitationAndEmailOutboxCommitAtomically(t *testing.T) {
	db, ctx := openOrganizationIntegrationDB(t)
	outbox := notificationinfra.NewStore(db)
	organizationID, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	ownerID, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	if err := db.Create(&orgRow{ID: organizationID, Name: "Example", CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("create organization: %v", err)
	}
	if err := db.Create(&memberRow{ID: ownerID, OrganizationID: organizationID, UserID: "00000000-0000-4000-8000-000000000001", Role: domain.RoleOwner, Status: "active", CreatedAt: now, UpdatedAt: now}).Error; err != nil {
		t.Fatalf("create organization owner: %v", err)
	}
	store := NewStore(db, outbox)
	firstInvitation := invitation(t, organizationID, now, "first-invitation-token")
	firstMail := preparedMail(t, now, "")
	if err := store.Invite(ctx, "00000000-0000-4000-8000-000000000001", firstInvitation, firstMail); err != nil {
		t.Fatalf("commit invitation and notification: %v", err)
	}
	secondInvitation := invitation(t, organizationID, now, "second-invitation-token")
	duplicateMail := preparedMail(t, now, firstMail.ID)
	if err := store.Invite(ctx, "00000000-0000-4000-8000-000000000001", secondInvitation, duplicateMail); err == nil {
		t.Fatal("duplicate outbox identifier unexpectedly committed")
	}
	var invitationCount, emailCount, auditCount int64
	if err := db.Model(&invitationRow{}).Where("id = ?", secondInvitation.ID).Count(&invitationCount).Error; err != nil {
		t.Fatalf("query rolled-back invitation: %v", err)
	}
	if err := db.Table("email_outbox").Where("id = ?", firstMail.ID).Count(&emailCount).Error; err != nil {
		t.Fatalf("query committed email: %v", err)
	}
	if err := db.Model(&auditRow{}).Count(&auditCount).Error; err != nil {
		t.Fatalf("query audit events: %v", err)
	}
	if invitationCount != 0 || emailCount != 1 || auditCount != 1 {
		t.Fatalf("after failed outbox insert, invitation count=%d email count=%d audit count=%d", invitationCount, emailCount, auditCount)
	}
}

func openOrganizationIntegrationDB(t *testing.T) (*gorm.DB, context.Context) {
	t.Helper()
	dsn := os.Getenv("KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN")
	if dsn == "" {
		t.Skip("set KNOWLEDGE_CORE_NOTIFICATION_TEST_DSN to a dedicated disposable PostgreSQL database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	admin, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatalf("connect to designated PostgreSQL database: %v", err)
	}
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create isolated schema name: %v", err)
	}
	schema := "kc_organization_mail_test_" + hex.EncodeToString(random[:])
	quotedSchema := (pgx.Identifier{schema}).Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quotedSchema); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("create isolated schema: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()
		if _, err := admin.Exec(cleanupCtx, "DROP SCHEMA "+quotedSchema+" CASCADE"); err != nil {
			t.Errorf("drop isolated schema: %v", err)
		}
		if err := admin.Close(cleanupCtx); err != nil {
			t.Errorf("close PostgreSQL integration connection: %v", err)
		}
	})
	if _, err := admin.Exec(ctx, "SET search_path TO "+quotedSchema); err != nil {
		t.Fatalf("set isolated schema: %v", err)
	}
	_, err = admin.Exec(ctx, `CREATE TABLE organizations (
		id uuid PRIMARY KEY, name text NOT NULL, owner_membership_id uuid,
		created_at timestamptz NOT NULL, updated_at timestamptz NOT NULL
	);
	CREATE TABLE memberships (
		id uuid PRIMARY KEY, organization_id uuid NOT NULL, user_id uuid NOT NULL,
		role text NOT NULL, status text NOT NULL, created_at timestamptz NOT NULL,
		updated_at timestamptz NOT NULL
	);
	CREATE TABLE organization_invitations (
		id uuid PRIMARY KEY, organization_id uuid NOT NULL, email text NOT NULL,
		role text NOT NULL, invited_by uuid NOT NULL, token_hash char(64) NOT NULL UNIQUE,
		expires_at timestamptz NOT NULL, accepted_at timestamptz, revoked_at timestamptz,
		created_at timestamptz NOT NULL
	);
	CREATE TABLE audit_events (
		id uuid PRIMARY KEY, organization_id uuid, actor_user_id uuid, action text NOT NULL,
		target_id text NOT NULL, result text NOT NULL, request_id text NOT NULL DEFAULT '',
		created_at timestamptz NOT NULL
	);
	CREATE TABLE email_outbox (
		id uuid PRIMARY KEY, recipient text NOT NULL, subject text NOT NULL,
		ciphertext text NOT NULL, state text NOT NULL, attempts integer NOT NULL DEFAULT 0,
		available_at timestamptz NOT NULL, locked_until timestamptz,
		expires_at timestamptz NOT NULL, created_at timestamptz NOT NULL
	);`)
	if err != nil {
		t.Fatalf("create organization and notification tables: %v", err)
	}
	schemaDSN, err := organizationDSNWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("configure schema connection: %v", err)
	}
	db, err := gorm.Open(postgres.Open(schemaDSN), &gorm.Config{TranslateError: true, Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open GORM PostgreSQL connection: %v", err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatalf("get PostgreSQL connection pool: %v", err)
	}
	pool.SetMaxOpenConns(4)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Errorf("close PostgreSQL connection pool: %v", err)
		}
	})
	return db, ctx
}

func organizationDSNWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errors.New("PostgreSQL DSN must be a postgres URL")
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func invitation(t *testing.T, organizationID string, now time.Time, tokenHash string) application.Invitation {
	t.Helper()
	id, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return application.Invitation{ID: id, OrganizationID: organizationID, Email: "invitee@example.com", Role: domain.RoleMember, TokenHash: tokenHash, ExpiresAt: now.Add(time.Hour).Unix()}
}

func preparedMail(t *testing.T, now time.Time, id string) notification.PreparedEmail {
	t.Helper()
	if id == "" {
		generated, err := cryptoutil.NewID()
		if err != nil {
			t.Fatal(err)
		}
		id = generated
	}
	return notification.PreparedEmail{ID: id, Recipient: "invitee@example.com", Subject: "fixed subject", Ciphertext: "encrypted-body", AvailableAt: now, ExpiresAt: now.Add(time.Hour)}
}
