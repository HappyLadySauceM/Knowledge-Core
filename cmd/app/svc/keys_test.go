package svc

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"

	appoptions "github.com/HappyLadySauceM/Knowledge-Core/cmd/app/options"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

func testAccessSecret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.StdEncoding.EncodeToString(b)
}

func TestAccessKeyFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv(accessKeyEnv, "")
	db := config.DatabaseConfig{Driver: "postgres"}
	path := filepath.Join("data", "knowledge-core.access-key")
	key, err := accessKey(db, nil)
	if err != nil || len(key) != 32 {
		t.Fatal("generation failed", err)
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unsafe file", err)
	}
	again, err := accessKey(db, nil)
	if err != nil || !bytes.Equal(key, again) {
		t.Fatal("key changed", err)
	}
	other, err := accessKey(config.DatabaseConfig{Driver: "sqlite", Path: "other.db"}, nil)
	if err != nil || bytes.Equal(other, key) {
		t.Fatal("keys not independent", err)
	}
	if err := os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := accessKey(db, nil); err == nil {
		t.Fatal("accepted public key file")
	}
	t.Setenv(accessKeyEnv, testAccessSecret())
	if _, err := accessKey(db, nil); err != nil {
		t.Fatal("explicit key did not take precedence")
	}
	t.Setenv(accessKeyEnv, "")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../other.db.access-key", path); err != nil {
		t.Fatal(err)
	}
	if _, err := accessKey(db, nil); err == nil {
		t.Fatal("accepted symlink")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	invalid := strings.Repeat("!", 44)
	if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := accessKey(db, nil); err == nil {
		t.Fatal("accepted malformed key")
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != invalid {
		t.Fatal("damaged key replaced")
	}
}

func TestAccessCredentialRestart(t *testing.T) {
	for _, kind := range []string{"oauth", "smtp", "legacy"} {
		t.Run(kind, func(t *testing.T) {
			ctx := t.Context()
			t.Setenv(accessKeyEnv, "")
			t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "")
			cfg := appoptions.NewOptions().RuntimeConfig()
			cfg.Server.StartupTimeout = 30 * time.Second
			cfg.Database.Path = filepath.Join(t.TempDir(), "site.db")
			cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "media")
			path := cfg.Database.Path + ".access-key"
			start := func() *ServiceContext {
				t.Helper()
				s, err := NewServiceContext(ctx, cfg)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = s.Close() })
				return s
			}
			reject := func() {
				t.Helper()
				s, err := NewServiceContext(ctx, cfg)
				if s != nil {
					_ = s.Close()
				}
				if err == nil || !strings.Contains(err.Error(), "access encryption key") {
					t.Fatal("expected access key failure", err)
				}
			}
			secret := testAccessSecret()
			if kind == "legacy" {
				t.Setenv(accessKeyEnv, secret)
			}
			s := start()
			auth, err := s.Identity.AuthSettings(ctx)
			if err != nil || !auth.Ready {
				t.Fatal("OAuth not ready", err)
			}
			mail, err := s.Identity.Mail().Settings(ctx)
			if err != nil || !mail.Ready {
				t.Fatal("SMTP not ready", err)
			}
			if kind != "smtp" {
				auth.Channels["github"] = identity.Channel{ClientID: "test", Secret: "fixture-oauth-password"}
				if _, err := s.Identity.SaveAuth(ctx, auth); err != nil {
					t.Fatal(err)
				}
			}
			if kind != "oauth" {
				mail.Host, mail.Port, mail.From = "smtp.example.invalid", 587, "noreply@example.org"
				mail.Enabled, mail.Username = true, "test"
				mail.Password = "fixture-smtp-password"
				if err := s.Identity.Mail().Save(ctx, mail); err != nil {
					t.Fatal(err)
				}
			}
			if kind == "smtp" {
				if err := s.Identity.Register(ctx, "reader@example.org"); err != nil {
					t.Fatal(err)
				}
			}
			for _, table := range []string{"identity_settings", "notification_settings"} {
				var bodies []string
				if err := s.DB.Table(table).Pluck("body", &bodies).Error; err != nil {
					t.Fatal(err)
				}
				if strings.Contains(strings.Join(bodies, ""), "fixture-") {
					t.Fatal("plaintext credential stored")
				}
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if kind == "legacy" {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("explicit key persisted")
				}
				t.Setenv(accessKeyEnv, "")
				reject()
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("lost legacy key replaced")
				}
				if err := os.WriteFile(path, []byte(secret), 0600); err != nil {
					t.Fatal(err)
				}
			}
			t.Setenv(accessKeyEnv, "bad")
			reject()
			t.Setenv(accessKeyEnv, testAccessSecret())
			reject()
			t.Setenv(accessKeyEnv, "")
			s = start()
			auth, err = s.Identity.AuthSettings(ctx)
			ch := auth.Channels["github"]
			if err != nil || ch.Secret != "" || ch.HasSecret != (kind != "smtp") {
				t.Fatal("OAuth recovery failed", err)
			}
			mail, err = s.Identity.Mail().Settings(ctx)
			if err != nil || mail.Password != "" || mail.HasPassword != (kind != "oauth") {
				t.Fatal("SMTP recovery failed", err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			reject()
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatal("missing key replaced")
			}
		})
	}
}

func TestQueuedMailKeyRecovery(t *testing.T) {
	for _, independent := range []bool{false, true} {
		t.Run(map[bool]string{true: "explicit", false: "derived"}[independent], func(t *testing.T) {
			t.Setenv(accessKeyEnv, "")
			t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "")
			cfg := appoptions.NewOptions().RuntimeConfig()
			cfg.Server.StartupTimeout = 30 * time.Second
			cfg.Database.Path = filepath.Join(t.TempDir(), "queue.db")
			cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "media")
			if independent {
				cfg.Notification.PayloadEncryptionKey = testAccessSecret()
			}
			ctx := t.Context()
			s, err := NewServiceContext(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			now := time.Now().UTC()
			message, err := s.Notification.Prepare(ctx, contracts.EmailCommand{Template: contracts.TemplateEmailVerification, Recipient: "reader@example.org", Variables: map[string]string{"action_url": "https://example.org/verify"}, AvailableAt: now, ExpiresAt: now.Add(time.Hour)})
			if err != nil {
				t.Fatal(err)
			}
			if err := notification.NewStore(s.DB).Enqueue(ctx, message); err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			path := cfg.Database.Path + ".access-key"
			if err := os.Rename(path, path+".backup"); err != nil {
				t.Fatal(err)
			}
			if !independent {
				for _, secret := range []string{"", testAccessSecret()} {
					t.Setenv(accessKeyEnv, secret)
					other, err := NewServiceContext(ctx, cfg)
					if other != nil {
						_ = other.Close()
					}
					if err == nil || !strings.Contains(err.Error(), "queued email") {
						t.Fatal("unprotected queue", err)
					}
				}
				t.Setenv(accessKeyEnv, "")
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("queue key replaced")
				}
				if err := os.Rename(path+".backup", path); err != nil {
					t.Fatal(err)
				}
			}
			restored, err := NewServiceContext(ctx, cfg)
			if err != nil {
				t.Fatal(err)
			}
			defer restored.Close()
		})
	}
}

func TestQueueStartupAndSweep(t *testing.T) {
	ctx := t.Context()
	t.Setenv(accessKeyEnv, "")
	t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "")
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Server.StartupTimeout = 30 * time.Second
	cfg.Database.Path = filepath.Join(t.TempDir(), "queue.db")
	cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "media")
	start := func() *ServiceContext {
		t.Helper()
		s, err := NewServiceContext(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.Close() })
		return s
	}
	s := start()
	now := time.Now().UTC()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	enqueue := func(id string, expires time.Time, attempts int, lease *time.Time, ciphertext string) {
		t.Helper()
		msg := contracts.PreparedEmail{ID: id, Recipient: "reader@example.org", Subject: "fixture", AvailableAt: past.Add(-time.Hour), ExpiresAt: expires, Ciphertext: ciphertext}
		if err := notification.NewStore(s.DB).Enqueue(ctx, msg); err != nil {
			t.Fatal(err)
		}
		values := map[string]any{"attempts": attempts}
		if lease != nil {
			values["state"] = "sending"
			values["locked_until"] = *lease
		}
		if err := s.DB.Table("email_outbox").Where("id=?", id).Updates(values).Error; err != nil {
			t.Fatal(err)
		}
	}
	enqueue("expired", past, 0, nil, "corrupt")
	enqueue("exhausted", future, 6, nil, "corrupt")
	enqueue("expired-lease", past, 1, &past, "corrupt")
	enqueue("spent-lease", future, 6, &past, "corrupt")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	path := cfg.Database.Path + ".access-key"
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	s = start()
	msg, err := s.Notification.Prepare(ctx, contracts.EmailCommand{Template: contracts.TemplateEmailVerification, Recipient: "reader@example.org", Variables: map[string]string{"action_url": "https://example.org/verify"}, AvailableAt: now, ExpiresAt: future})
	if err != nil {
		t.Fatal(err)
	}
	enqueue("pending", future, 0, nil, msg.Ciphertext)
	enqueue("live-lease", past, 6, &future, msg.Ciphertext)
	enqueue("retry", future, 2, &past, msg.Ciphertext)
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = start()
	store := notification.NewStore(s.DB)
	count, err := store.Sweep(ctx, 20)
	if err != nil || count != 4 {
		t.Fatal("unexpected sweep", count, err)
	}
	var retained, cleared int64
	if err := s.DB.Table("email_outbox").Where("state IN ('pending','sending') AND ciphertext=?", msg.Ciphertext).Count(&retained).Error; err != nil || retained != 3 {
		t.Fatal("lost recoverable mail", err)
	}
	if err := s.DB.Table("email_outbox").Where("state='failed' AND ciphertext='' AND locked_until IS NULL").Count(&cleared).Error; err != nil || cleared != 4 {
		t.Fatal("stale mail not cleared", err)
	}
	for _, id := range []string{"pending", "live-lease", "retry"} {
		row := s.DB.Table("email_outbox").Where("id=?", id)
		if err := row.Update("ciphertext", "").Error; err != nil {
			t.Fatal(err)
		}
		if err := store.CheckQueuedKey(ctx, mustQueueKey(t, cfg.Database)); err == nil {
			t.Fatal("empty live ciphertext accepted", id)
		}
		if err := s.DB.Table("email_outbox").Where("id=?", id).Update("ciphertext", msg.Ciphertext).Error; err != nil {
			t.Fatal(err)
		}
	}
}

func mustQueueKey(t *testing.T, db config.DatabaseConfig) []byte {
	t.Helper()
	key, err := accessKey(db, nil)
	if err != nil {
		t.Fatal(err)
	}
	derived := sha256.Sum256(append([]byte("notification-payload:"), key...))
	return derived[:]
}

func TestMixedQueueRejectsWrongKeyWithoutReplacingFile(t *testing.T) {
	ctx := t.Context()
	t.Setenv(accessKeyEnv, "")
	t.Setenv("KNOWLEDGE_CORE_AI_ENCRYPTION_KEY", "")
	cfg := appoptions.NewOptions().RuntimeConfig()
	cfg.Server.StartupTimeout = 30 * time.Second
	cfg.Database.Path = filepath.Join(t.TempDir(), "mixed.db")
	cfg.Media.LocalRoot = filepath.Join(t.TempDir(), "media")
	cfg.Notification.PayloadEncryptionKey = testAccessSecret()
	s, err := NewServiceContext(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Now().UTC()
	other := testAccessSecret()
	for i, secret := range []string{cfg.Notification.PayloadEncryptionKey, other} {
		key, err := base64.StdEncoding.DecodeString(secret)
		if err != nil {
			t.Fatal(err)
		}
		sealed, err := cryptoutil.NewCrypto(key).Seal("fixture")
		if err != nil {
			t.Fatal(err)
		}
		msg := contracts.PreparedEmail{ID: []string{"first", "second"}[i], Recipient: "reader@example.org", Subject: "fixture", AvailableAt: now.Add(time.Minute), ExpiresAt: now.Add(time.Hour), Ciphertext: sealed}
		if err := notification.NewStore(s.DB).Enqueue(ctx, msg); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	path := cfg.Database.Path + ".access-key"
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{cfg.Notification.PayloadEncryptionKey, other, "invalid"} {
		cfg.Notification.PayloadEncryptionKey = secret
		service, err := NewServiceContext(ctx, cfg)
		if service != nil {
			_ = service.Close()
		}
		if err == nil || (!strings.Contains(err.Error(), "queued email") && !strings.Contains(err.Error(), "invalid notification key")) {
			t.Fatal("unsafe queue accepted", err)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected key creation")
		}
	}
}
