package infrastructure

import (
	"context"
	"crypto/rand"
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

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/config"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/database"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	migrations "github.com/HappyLadySauceM/Knowledge-Core/sql/sqlite"
	"github.com/jackc/pgx/v5"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func postgresOutboxDatabase(t *testing.T) (*gorm.DB, context.Context) {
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
	schema := "kc_notification_test_" + hex.EncodeToString(random[:])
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
		t.Fatalf("set PostgreSQL integration schema: %v", err)
	}
	applyOutboxMigrations(t, ctx, admin)

	schemaDSN, err := postgresDSNWithSearchPath(dsn, schema)
	if err != nil {
		t.Fatalf("configure PostgreSQL schema path: %v", err)
	}
	db, err := gorm.Open(postgres.Open(schemaDSN), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatalf("open GORM PostgreSQL connection: %v", err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatalf("get PostgreSQL connection pool: %v", err)
	}
	pool.SetMaxOpenConns(8)
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Errorf("close PostgreSQL connection pool: %v", err)
		}
	})
	return db, ctx
}

func TestOutboxAppendUsesCallerTransactionAndClaimsExclusively(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			db, ctx := outboxDatabase(t, backend)
			runOutboxTransitions(t, db, ctx)
		})
	}
}
func runOutboxTransitions(t *testing.T, db *gorm.DB, ctx context.Context) {
	t.Helper()
	store := NewStore(db)
	now := time.Now().UTC()
	message := preparedEmail(t, now)

	tx := db.WithContext(ctx).Begin()
	if tx.Error != nil {
		t.Fatalf("begin rollback transaction: %v", tx.Error)
	}
	if err := NewStore(tx).Enqueue(ctx, message); err != nil {
		_ = tx.Rollback().Error
		t.Fatalf("append email inside caller transaction: %v", err)
	}
	if err := tx.Rollback().Error; err != nil {
		t.Fatalf("rollback caller transaction: %v", err)
	}
	var count int64
	if err := db.WithContext(ctx).Model(&outboxRow{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("rolled-back email count = %d, error = %v", count, err)
	}

	if err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error { return NewStore(tx).Enqueue(ctx, message) }); err != nil {
		t.Fatalf("commit email to outbox: %v", err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id=?", message.ID).Update("attempts", domain.MaxDeliveryAttempts+1).Error; err == nil {
		t.Fatal("production schema accepted excessive delivery attempts")
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id=?", message.ID).Update("state", "sending").Error; err == nil {
		t.Fatal("production schema accepted sending without a lease")
	}

	peer := store
	if db.Dialector.Name() == "sqlite" {
		var path string
		if err := db.Raw("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path).Error; err != nil {
			t.Fatal(err)
		}
		peerDB := openOutboxSQLite(t, ctx, path)
		peer = NewStore(peerDB)
	}
	start := make(chan struct{})
	results := make(chan *application.OutboxMessage, 2)
	errorsFound := make(chan error, 2)
	var workers sync.WaitGroup
	for index := range 2 {
		workers.Add(1)
		claimer := []*Store{store, peer}[index]
		go func() {
			defer workers.Done()
			<-start
			claimed, err := claimer.Claim(ctx)
			if err != nil {
				errorsFound <- err
				return
			}
			results <- claimed
		}()
	}
	close(start)
	workers.Wait()
	close(results)
	close(errorsFound)
	for err := range errorsFound {
		if err != nil {
			t.Fatalf("claim notification from concurrent worker: %v", err)
		}
	}
	claimedCount := 0
	for result := range results {
		if result != nil {
			claimedCount++
			if result.ID != message.ID || result.Attempts != 1 || result.LeaseRemaining <= 0 || result.LeaseRemaining > time.Minute || result.ExpiresIn <= 0 || result.ExpiresIn > time.Hour {
				t.Fatalf("claimed message = %+v", result)
			}
		}
	}
	if claimedCount != 1 {
		t.Fatalf("concurrent workers claimed %d messages, want exactly one", claimedCount)
	}
	if err := store.Complete(ctx, message.ID, 1); err != nil {
		t.Fatalf("complete claimed notification: %v", err)
	}
	if _, err := store.Retry(ctx, message.ID, 1, time.Minute); !errors.Is(err, domain.ErrLeaseLost) {
		t.Fatalf("retry after successful completion error = %v, want lease loss", err)
	}
	var persisted outboxRow
	if err := db.WithContext(ctx).First(&persisted, "id = ?", message.ID).Error; err != nil {
		t.Fatalf("read completed notification: %v", err)
	}
	if persisted.State != "sent" || persisted.Ciphertext != "" {
		t.Fatalf("completed outbox row retained sensitive payload or wrong state: %+v", persisted)
	}

	retryMessage := preparedEmail(t, now)
	if err := store.Enqueue(ctx, retryMessage); err != nil {
		t.Fatalf("append retry scheduling test notification: %v", err)
	}
	retryLease, err := store.Claim(ctx)
	if err != nil || retryLease == nil || retryLease.ID != retryMessage.ID {
		t.Fatalf("claim retry scheduling test notification: message=%+v err=%v", retryLease, err)
	}
	result, err := store.Retry(ctx, retryMessage.ID, retryLease.Attempts, 30*time.Second)
	if err != nil || result != application.RetryScheduled {
		t.Fatalf("schedule retry using database time: %v", err)
	}
	var retryRow outboxRow
	if err := db.WithContext(ctx).First(&retryRow, "id=?", retryMessage.ID).Error; err != nil {
		t.Fatal(err)
	}
	databaseTime, err := databaseNow(db.WithContext(ctx))
	retryInSeconds := retryRow.AvailableAt.Sub(databaseTime).Seconds()
	if err != nil || retryRow.State != "pending" || retryInSeconds < 29 || retryInSeconds > 30 {
		t.Fatal("retry was not scheduled near database time", retryInSeconds, err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id=?", retryMessage.ID).Update("available_at", databaseTime.Add(-3*time.Minute)).Error; err != nil {
		t.Fatal(err)
	}
	stats, err := store.Stats(ctx)
	if err != nil || stats.Pending != 1 || stats.Sending != 0 || stats.Failed != 0 || stats.OldestPendingAge < 2*time.Minute || stats.OldestPendingAge > 4*time.Minute {
		t.Fatalf("outbox snapshot = %+v, error=%v; want one pending message due for about three minutes", stats, err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", retryMessage.ID).Updates(map[string]any{"state": "sent", "ciphertext": ""}).Error; err != nil {
		t.Fatalf("finish retry scheduling test notification: %v", err)
	}

	terminalMessage := preparedEmail(t, now)
	if err := store.Enqueue(ctx, terminalMessage); err != nil {
		t.Fatalf("append terminal retry test notification: %v", err)
	}
	terminalLease, err := store.Claim(ctx)
	if err != nil || terminalLease == nil || terminalLease.ID != terminalMessage.ID {
		t.Fatalf("claim terminal retry test notification: message=%+v err=%v", terminalLease, err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", terminalMessage.ID).Update("expires_at", time.Now().UTC().Add(10*time.Second)).Error; err != nil {
		t.Fatalf("make retry delay exceed database-computed expiry: %v", err)
	}
	terminalResult, err := store.Retry(ctx, terminalMessage.ID, terminalLease.Attempts, 30*time.Second)
	if err != nil || terminalResult != application.RetryTerminal {
		t.Fatalf("retry near-expiry message = %q, error=%v; want terminal", terminalResult, err)
	}
	var terminalRow outboxRow
	if err := db.WithContext(ctx).First(&terminalRow, "id = ?", terminalMessage.ID).Error; err != nil || terminalRow.State != "failed" || terminalRow.Ciphertext != "" {
		t.Fatalf("terminal retry row = %+v, error=%v; want failed state with cleared payload", terminalRow, err)
	}

	if err := store.Enqueue(ctx, preparedEmail(t, now.Add(-2*time.Hour))); err != nil {
		t.Fatalf("append expired pending notification: %v", err)
	}
	var expiredPending outboxRow
	if err := db.WithContext(ctx).Where("state = ?", "pending").First(&expiredPending).Error; err != nil {
		t.Fatalf("read expired pending notification: %v", err)
	}
	second := preparedEmail(t, now)
	second.AvailableAt = now.Add(-time.Hour)
	second.ExpiresAt = now.Add(time.Hour)
	if err := store.Enqueue(ctx, second); err != nil {
		t.Fatalf("append exhausted notification: %v", err)
	}
	third := preparedEmail(t, now)
	third.AvailableAt = now.Add(-2 * time.Hour)
	third.ExpiresAt = now.Add(-time.Hour)
	if err := store.Enqueue(ctx, third); err != nil {
		t.Fatalf("append expired notification with an active lease: %v", err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", second.ID).Updates(map[string]any{"state": "sending", "attempts": domain.MaxDeliveryAttempts, "locked_until": time.Now().UTC().Add(-time.Second)}).Error; err != nil {
		t.Fatalf("prepare exhausted expired lease: %v", err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", third.ID).Updates(map[string]any{"state": "sending", "attempts": 1, "locked_until": time.Now().UTC().Add(time.Minute)}).Error; err != nil {
		t.Fatalf("prepare active expired lease: %v", err)
	}
	swept, err := store.Sweep(ctx, 100)
	if err != nil || swept != 2 {
		t.Fatalf("sweep removed %d rows, error = %v; want expired pending and exhausted expired lease", swept, err)
	}
	for _, id := range []string{expiredPending.ID, second.ID} {
		var row outboxRow
		if err := db.WithContext(ctx).First(&row, "id = ?", id).Error; err != nil || row.State != "failed" || row.Ciphertext != "" {
			t.Fatalf("expired outbox row %s = %+v, error = %v; payload must be cleared", id, row, err)
		}
	}
	var active outboxRow
	if err := db.WithContext(ctx).First(&active, "id = ?", third.ID).Error; err != nil || active.State != "sending" || active.Ciphertext == "" {
		t.Fatalf("active lease was swept: row=%+v err=%v", active, err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", third.ID).Update("locked_until", time.Now().UTC().Add(-time.Second)).Error; err != nil {
		t.Fatalf("expire active lease for cleanup test: %v", err)
	}
	swept, err = store.Sweep(ctx, 100)
	if err != nil || swept != 1 {
		t.Fatalf("sweep of ended expired lease removed %d rows, error = %v; want 1", swept, err)
	}

	rollbackIDs := make([]string, 0, 2)
	for range 2 {
		expired := preparedEmail(t, now)
		expired.AvailableAt = now.Add(-2 * time.Hour)
		expired.ExpiresAt = now.Add(-time.Hour)
		if err := store.Enqueue(ctx, expired); err != nil {
			t.Fatal(err)
		}
		rollbackIDs = append(rollbackIDs, expired.ID)
	}
	if err := db.Callback().Update().Before("gorm:update").Register("test:fail-sweep", func(tx *gorm.DB) { tx.AddError(errors.New("injected bulk update failure")) }); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Sweep(ctx, 100); !errors.Is(err, application.ErrUnavailable) {
		t.Fatal("bulk error lost classification", err)
	}
	for _, id := range rollbackIDs {
		var row outboxRow
		if err := db.First(&row, "id=?", id).Error; err != nil || row.State != "pending" || row.Ciphertext == "" {
			t.Fatal("failed bulk sweep mutated state", err)
		}
	}
	if err := db.Callback().Update().Remove("test:fail-sweep"); err != nil {
		t.Fatal(err)
	}
	if count, err := store.Sweep(ctx, 100); err != nil || count != 2 {
		t.Fatal("bulk retry after rollback", err)
	}

	// Count UPDATE statements, so a per-row implementation fails this regression.
	// 统计 UPDATE 语句，使逐行实现无法通过此回归。
	var updateCalls int
	if err := db.Callback().Update().Before("gorm:update").Register("test:count-sweep", func(tx *gorm.DB) {
		if tx.Statement.Table == "email_outbox" {
			updateCalls++
		}
	}); err != nil {
		t.Fatal(err)
	}
	for range application.MaxSweepBatch + 1 {
		expired := preparedEmail(t, now)
		expired.AvailableAt = now.Add(-2 * time.Hour)
		expired.ExpiresAt = now.Add(-time.Hour)
		if err := store.Enqueue(ctx, expired); err != nil {
			t.Fatal(err)
		}
	}
	updateCalls = 0
	if count, err := store.Sweep(ctx, application.MaxSweepBatch+50); err != nil || count != int64(application.MaxSweepBatch) || updateCalls != 1 {
		t.Fatalf("bulk sweep: count=%d updates=%d error=%v", count, updateCalls, err)
	}
	updateCalls = 0
	if count, err := store.Sweep(ctx, application.MaxSweepBatch); err != nil || count != 1 || updateCalls != 1 {
		t.Fatalf("remaining sweep: %d updates=%d %v", count, updateCalls, err)
	}
	updateCalls = 0
	if count, err := store.Sweep(ctx, application.MaxSweepBatch); err != nil || count != 0 || updateCalls != 0 {
		t.Fatalf("empty sweep: %d updates=%d %v", count, updateCalls, err)
	}
	if err := db.Callback().Update().Remove("test:count-sweep"); err != nil {
		t.Fatal(err)
	}

	stale := preparedEmail(t, now)
	if err := store.Enqueue(ctx, stale); err != nil {
		t.Fatalf("append lease generation test notification: %v", err)
	}
	firstLease, err := store.Claim(ctx)
	if err != nil || firstLease == nil || firstLease.ID != stale.ID {
		t.Fatalf("claim first lease: message=%+v err=%v", firstLease, err)
	}
	if err := db.WithContext(ctx).Model(&outboxRow{}).Where("id = ?", stale.ID).Update("locked_until", time.Now().UTC().Add(-time.Second)).Error; err != nil {
		t.Fatalf("expire first lease: %v", err)
	}
	secondLease, err := store.Claim(ctx)
	if err != nil || secondLease == nil || secondLease.Attempts != 2 {
		t.Fatalf("claim replacement lease: message=%+v err=%v", secondLease, err)
	}
	if _, err := store.Retry(ctx, stale.ID, firstLease.Attempts, time.Minute); !errors.Is(err, domain.ErrLeaseLost) {
		t.Fatalf("stale retry error = %v, want lease loss", err)
	}
	if err := store.Complete(ctx, stale.ID, firstLease.Attempts); !errors.Is(err, domain.ErrLeaseLost) {
		t.Fatalf("stale completion error = %v, want lease loss", err)
	}
	if err := store.Complete(ctx, stale.ID, secondLease.Attempts); err != nil {
		t.Fatalf("complete replacement lease: %v", err)
	}

	if db.Dialector.Name() == "sqlite" {
		if err := db.Exec("CREATE TRIGGER skip_email_claim_update BEFORE UPDATE ON email_outbox WHEN NEW.state='sending' BEGIN SELECT RAISE(IGNORE); END").Error; err != nil {
			t.Fatal(err)
		}
	} else {
		if err := db.Exec(`CREATE FUNCTION skip_email_claim_update() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.state='sending' THEN RETURN NULL; END IF; RETURN NEW; END $$`).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("CREATE TRIGGER skip_email_claim_update BEFORE UPDATE ON email_outbox FOR EACH ROW EXECUTE FUNCTION skip_email_claim_update()").Error; err != nil {
			t.Fatal(err)
		}
	}
	noRowMessage := preparedEmail(t, now)
	if err := store.Enqueue(ctx, noRowMessage); err != nil {
		t.Fatalf("append claim no-row test notification: %v", err)
	}
	claimed, err := store.Claim(ctx)
	if err != nil || claimed != nil {
		t.Fatalf("claim whose update returned no row = %+v, error=%v; want no message and no error", claimed, err)
	}
	if db.Dialector.Name() == "sqlite" {
		if err := db.Exec("DROP TRIGGER skip_email_claim_update").Error; err != nil {
			t.Fatal(err)
		}
	} else {
		if err := db.Exec("DROP TRIGGER skip_email_claim_update ON email_outbox").Error; err != nil {
			t.Fatal(err)
		}
		if err := db.Exec("DROP FUNCTION skip_email_claim_update()").Error; err != nil {
			t.Fatal(err)
		}
	}

}

// applyOutboxMigrations verifies leases against the complete production schema rather than a substitute table.
// applyOutboxMigrations 使用完整生产迁移验证租约，而非替代建表语句。
func applyOutboxMigrations(t *testing.T, ctx context.Context, db *pgx.Conn) {
	t.Helper()
	var files []string
	err := filepath.WalkDir("../../../sql/migrations", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && strings.HasSuffix(path, ".sql") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no production migrations found")
	}
	sort.Slice(files, func(i, j int) bool { return filepath.Base(files[i]) < filepath.Base(files[j]) })
	for _, path := range files {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			t.Fatalf("migration %s: %v", path, err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

func postgresDSNWithSearchPath(dsn, schema string) (string, error) {
	parsed, err := url.Parse(dsn)
	if err != nil || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errors.New("PostgreSQL DSN must be a postgres URL")
	}
	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()
	return parsed.String(), nil
}

func preparedEmail(t *testing.T, now time.Time) application.PreparedEmail {
	t.Helper()
	id, err := cryptoutil.NewID()
	if err != nil {
		t.Fatal(err)
	}
	return application.PreparedEmail{ID: id, Recipient: "user@example.com", Subject: "fixed subject", Ciphertext: "encrypted-payload", AvailableAt: now.Add(-time.Second), ExpiresAt: now.Add(time.Hour)}
}

func TestExhaustedPendingDeliveryTerminatesBeforeExpiry(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			db, ctx := outboxDatabase(t, backend)
			store := NewStore(db)
			message := preparedEmail(t, time.Now().UTC())
			if err := store.Enqueue(ctx, message); err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&outboxRow{}).Where("id=?", message.ID).Update("attempts", domain.MaxDeliveryAttempts).Error; err != nil {
				t.Fatal(err)
			}
			if claimed, err := store.Claim(ctx); err != nil || claimed != nil {
				t.Fatal("exhausted pending message claimed", err)
			}
			if count, err := store.Sweep(ctx, 100); err != nil || count != 1 {
				t.Fatal("exhausted pending message stranded until expiry", count, err)
			}
			var row outboxRow
			if err := db.First(&row, "id=?", message.ID).Error; err != nil || row.State != "failed" || row.Ciphertext != "" || row.LockedUntil != nil {
				t.Fatal("terminal state or payload cleanup incorrect", err)
			}
		})
	}
}

type failingDeliveryCommit struct{ application.UnitOfWork }

func (w failingDeliveryCommit) Within(ctx context.Context, fn func(application.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx application.Transaction) error {
		if err := fn(tx); err != nil {
			return err
		}
		return errors.New("injected failure after delivery transition")
	})
}

func TestDeliveryWorkFailureRollsBackTransitionsAndResults(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			db, ctx := outboxDatabase(t, backend)
			store := NewStore(db)
			message := preparedEmail(t, time.Now().UTC())
			if err := store.Enqueue(ctx, message); err != nil {
				t.Fatal(err)
			}
			work := NewDeliveryWork(db)
			broken := application.NewTransactionalOutbox(failingDeliveryCommit{work})
			good := application.NewTransactionalOutbox(work)
			if claimed, err := broken.Claim(ctx); !errors.Is(err, application.ErrUnavailable) || claimed != nil {
				t.Fatal("failed transaction returned a claim", err)
			}
			var before outboxRow
			if err := db.First(&before, "id=?", message.ID).Error; err != nil || before.State != "pending" || before.Attempts != 0 || before.LockedUntil != nil {
				t.Fatal("claim partially committed", err)
			}
			claimed, err := good.Claim(ctx)
			if err != nil || claimed == nil {
				t.Fatal(err)
			}
			if err := db.First(&before, "id=?", message.ID).Error; err != nil {
				t.Fatal(err)
			}
			result, err := broken.Retry(ctx, message.ID, claimed.Attempts, time.Minute)
			if !errors.Is(err, application.ErrUnavailable) || result != "" {
				t.Fatal("failed transaction returned committed retry result", result, err)
			}
			var after outboxRow
			if err := db.First(&after, "id=?", message.ID).Error; err != nil || after.State != before.State || after.Attempts != before.Attempts || after.Ciphertext != before.Ciphertext || !after.AvailableAt.Equal(before.AvailableAt) || after.LockedUntil == nil || !after.LockedUntil.Equal(*before.LockedUntil) {
				t.Fatal("retry partially committed", err)
			}
			if err := broken.Complete(ctx, message.ID, claimed.Attempts); !errors.Is(err, application.ErrUnavailable) {
				t.Fatal(err)
			}
			if err := db.First(&after, "id=?", message.ID).Error; err != nil || after.State != "sending" || after.Ciphertext == "" {
				t.Fatal("completion partially committed", err)
			}
			if err := good.Complete(ctx, message.ID, claimed.Attempts); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				expired := preparedEmail(t, time.Now().UTC().Add(-2*time.Hour))
				if err := store.Enqueue(ctx, expired); err != nil {
					t.Fatal(err)
				}
			}
			if count, err := broken.Sweep(ctx, 100); !errors.Is(err, application.ErrUnavailable) || count != 0 {
				t.Fatal("failed sweep reported changes", count, err)
			}
			stats, err := good.Stats(ctx)
			if err != nil || stats.Pending != 2 || stats.Failed != 0 {
				t.Fatal("sweep partially committed", stats, err)
			}
			if stats, err := broken.Stats(ctx); !errors.Is(err, application.ErrUnavailable) || stats != (application.OutboxStats{}) {
				t.Fatal("failed transaction returned a queue snapshot", stats, err)
			}
			if count, err := good.Sweep(ctx, 100); err != nil || count != 2 {
				t.Fatal("sweep retry failed", count, err)
			}
		})
	}
}

func TestOutboxCancellationPreservesState(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			db, ctx := outboxDatabase(t, backend)
			store := NewStore(db)
			message := preparedEmail(t, time.Now().UTC())
			if err := store.Enqueue(ctx, message); err != nil {
				t.Fatal(err)
			}
			canceled, cancel := context.WithCancel(ctx)
			cancel()
			if claimed, err := store.Claim(canceled); !errors.Is(err, context.Canceled) || claimed != nil {
				t.Fatal("canceled claim produced a result", err)
			}
			claimed, err := store.Claim(ctx)
			if err != nil || claimed == nil || claimed.Attempts != 1 {
				t.Fatal("canceled claim changed attempt", err)
			}
			for _, cause := range []error{context.Canceled, context.DeadlineExceeded} {
				operationContext := canceled
				if cause == context.DeadlineExceeded {
					expired, stop := context.WithDeadline(ctx, time.Now().Add(-time.Second))
					defer stop()
					operationContext = expired
				}
				if err := store.Complete(operationContext, message.ID, 1); !errors.Is(err, cause) {
					t.Fatal("completion cancellation lost", err)
				}
				if result, err := store.Retry(operationContext, message.ID, 1, time.Minute); !errors.Is(err, cause) || result != "" {
					t.Fatal("retry cancellation lost", result, err)
				}
				if count, err := store.Sweep(operationContext, 100); !errors.Is(err, cause) || count != 0 {
					t.Fatal("sweep cancellation lost", count, err)
				}
				if _, err := store.Stats(operationContext); !errors.Is(err, cause) {
					t.Fatal("stats cancellation lost", err)
				}
				if err := store.Enqueue(operationContext, preparedEmail(t, time.Now().UTC())); !errors.Is(err, cause) {
					t.Fatal("enqueue cancellation lost", err)
				}
			}
			var row outboxRow
			if err := db.First(&row, "id=?", message.ID).Error; err != nil || row.State != "sending" || row.Attempts != 1 || row.Ciphertext == "" || row.LockedUntil == nil {
				t.Fatal("canceled operation changed state", err)
			}
			var count int64
			if err := db.Model(&outboxRow{}).Count(&count).Error; err != nil || count != 1 {
				t.Fatal("canceled enqueue persisted", count, err)
			}
			if err := store.Complete(ctx, message.ID, 1); err != nil {
				t.Fatal("valid lease lost after canceled operation", err)
			}
		})
	}
}

func openOutboxSQLite(t *testing.T, ctx context.Context, path string) *gorm.DB {
	t.Helper()
	db, pool, err := database.Open(ctx, config.DatabaseConfig{Driver: "sqlite", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Close(); err != nil {
			t.Error(err)
		}
	})
	return db
}
func outboxDatabase(t *testing.T, backend string) (*gorm.DB, context.Context) {
	t.Helper()
	if backend == "postgres" {
		return postgresOutboxDatabase(t)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	db := openOutboxSQLite(t, ctx, filepath.Join(t.TempDir(), "outbox.db"))
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return db, ctx
}
