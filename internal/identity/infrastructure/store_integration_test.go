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

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	notificationinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/security/cryptoutil"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestRegistrationTokenAndEmailOutboxCommitAtomically(t *testing.T) {
	db, ctx := openIdentityIntegrationDB(t)
	outbox := notificationinfra.NewStore(db)
	store := NewStore(db, nil, outbox)
	now := time.Now().UTC()
	firstToken := actionToken(t, now, "first-token-hash")
	firstEmail := preparedEmail(t, now, "")
	if err := store.CreateTokenAndMail(ctx, firstToken, firstEmail); err != nil {
		t.Fatalf("commit verification token and outbox: %v", err)
	}
	secondToken := actionToken(t, now, "second-token-hash")
	duplicateEmail := preparedEmail(t, now, firstEmail.ID)
	if err := store.CreateTokenAndMail(ctx, secondToken, duplicateEmail); err == nil {
		t.Fatal("duplicate outbox identifier unexpectedly committed")
	}
	var tokenCount, emailCount int64
	if err := db.Model(&tokenRow{}).Where("id = ?", secondToken.ID).Count(&tokenCount).Error; err != nil {
		t.Fatalf("query rolled-back verification token: %v", err)
	}
	if err := db.Table("email_outbox").Where("id = ?", firstEmail.ID).Count(&emailCount).Error; err != nil {
		t.Fatalf("query committed email: %v", err)
	}
	if tokenCount != 0 || emailCount != 1 {
		t.Fatalf("after failed outbox insert, rolled-back token count=%d committed email count=%d", tokenCount, emailCount)
	}
}

func openIdentityIntegrationDB(t *testing.T) (*gorm.DB, context.Context) {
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
	schema := "kc_identity_mail_test_" + hex.EncodeToString(random[:])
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
	_, err = admin.Exec(ctx, `CREATE TABLE action_tokens (
		id uuid PRIMARY KEY, user_id uuid, email text NOT NULL, purpose text NOT NULL,
		token_hash char(64) NOT NULL UNIQUE, expires_at timestamptz NOT NULL,
		consumed_at timestamptz, created_at timestamptz NOT NULL
	);
	CREATE TABLE email_outbox (
		id uuid PRIMARY KEY, recipient text NOT NULL, subject text NOT NULL,
		ciphertext text NOT NULL, state text NOT NULL, attempts integer NOT NULL DEFAULT 0,
		available_at timestamptz NOT NULL, locked_until timestamptz,
		expires_at timestamptz NOT NULL, created_at timestamptz NOT NULL
	);`)
	if err != nil {
		t.Fatalf("create identity and notification tables: %v", err)
	}
	schemaDSN, err := integrationDSNWithSearchPath(dsn, schema)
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

func integrationDSNWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errors.New("PostgreSQL DSN must be a postgres URL")
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func actionToken(t *testing.T, now time.Time, hash string) application.Token {
	t.Helper()
	id, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return application.Token{ID: id, Email: "user@example.com", Purpose: "email-verification", Hash: hash, ExpiresAt: now.Add(time.Hour).Unix()}
}

func preparedEmail(t *testing.T, now time.Time, id string) notification.PreparedEmail {
	t.Helper()
	if id == "" {
		generated, err := cryptoutil.NewID()
		if err != nil {
			t.Fatal(err)
		}
		id = generated
	}
	return notification.PreparedEmail{ID: id, Recipient: "user@example.com", Subject: "fixed subject", Ciphertext: "encrypted-body", AvailableAt: now, ExpiresAt: now.Add(time.Hour)}
}
