// Package infrastructure provides SQLite and PostgreSQL notification outbox adapters.
// Package infrastructure 提供 SQLite 和 PostgreSQL 通知发件箱适配器。
package infrastructure

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"

	"errors"
	"fmt"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	claimLease       = time.Minute
	maxDeliveryTries = domain.MaxDeliveryAttempts
)

// Store persists and claims email delivery rows from the configured database outbox.
// Store 负责持久化并认领所配置数据库发件箱中的邮件任务。
type Store struct {
	db    *gorm.DB
	bound bool
}

// NewStore creates the outbox adapter backed by the application's database connection.
// NewStore 使用应用程序的数据库连接创建发件箱适配器。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type outboxRow struct {
	ID                                 string `gorm:"primaryKey;type:uuid"`
	Recipient                          string
	Subject                            string
	Ciphertext                         string
	State                              string
	Attempts                           int
	AvailableAt                        time.Time
	LockedUntil                        *time.Time
	ExpiresAt                          time.Time
	Traceparent, Tracestate, RequestID string
	CreatedAt                          time.Time
}

func (outboxRow) TableName() string { return "email_outbox" }

// Enqueue inserts a prepared email through the caller's transaction so business state and notification intent commit together.
// Enqueue 使用调用方事务写入准备好的邮件，使业务状态与通知意图一同提交。
func (s *Store) Enqueue(ctx context.Context, message application.PreparedEmail) error {
	if s == nil || s.db == nil || ctx == nil || message.ID == "" || message.Recipient == "" || message.Subject == "" || message.Ciphertext == "" || message.AvailableAt.IsZero() || !message.ExpiresAt.After(message.AvailableAt) {
		return application.ErrInvalidCommand
	}
	delivery, err := domain.NewDelivery(message.ID, message.AvailableAt, message.ExpiresAt)
	if err != nil {
		return err
	}
	v := delivery.Snapshot()
	source := observability.Capture(ctx)
	row := outboxRow{Traceparent: source.Traceparent, Tracestate: source.Tracestate, RequestID: source.RequestID, ID: v.ID, Recipient: message.Recipient, Subject: message.Subject, Ciphertext: message.Ciphertext, State: string(v.State), AvailableAt: v.AvailableAt.UTC(), ExpiresAt: v.ExpiresAt.UTC(), CreatedAt: time.Now().UTC()}
	return storeError("enqueue email", s.db.WithContext(ctx).Create(&row).Error)
}

// Claim exclusively selects a candidate, then applies the domain transition using database time.
// Claim 排他选择候选任务，再使用数据库时间执行领域转换。
func (s *Store) Claim(ctx context.Context) (*application.OutboxMessage, error) {
	if s == nil || s.db == nil || ctx == nil {
		return nil, application.ErrInvalidConfiguration
	}
	var message *application.OutboxMessage
	err := s.within(ctx, func(tx *gorm.DB) error {
		var row outboxRow
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		if tx.Dialector.Name() == "sqlite" {
			err = tx.Where("attempts<? AND expires_at>? AND ((state='pending' AND available_at<=?) OR (state='sending' AND locked_until<=?))", domain.MaxDeliveryAttempts, now, now, now).Order("available_at,created_at,id").First(&row).Error
		} else {
			err = tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where(`attempts<? AND expires_at>clock_timestamp() AND ((state='pending' AND available_at<=clock_timestamp()) OR (state='sending' AND locked_until<=clock_timestamp()))`, domain.MaxDeliveryAttempts).Order("available_at,created_at,id").First(&row).Error
		}
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		now, err = databaseNow(tx)
		if err != nil {
			return err
		}
		delivery, err := restoreDelivery(row)
		if err != nil {
			return err
		}
		if err := delivery.Claim(now, claimLease); err != nil {
			if errors.Is(err, domain.ErrLeaseLost) {
				return nil
			}
			return err
		}
		v := delivery.Snapshot()
		r := tx.Model(&outboxRow{}).Where("id=? AND attempts=?", row.ID, row.Attempts).Updates(map[string]any{"state": v.State, "attempts": v.Attempts, "locked_until": v.LockedUntil})
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return nil
		}
		measured, err := databaseNow(tx)
		if err != nil {
			return err
		}
		message = &application.OutboxMessage{Traceparent: row.Traceparent, Tracestate: row.Tracestate, RequestID: row.RequestID, ID: row.ID, Recipient: row.Recipient, Subject: row.Subject, Ciphertext: row.Ciphertext, Attempts: v.Attempts, LeaseRemaining: v.LockedUntil.Sub(measured), ExpiresIn: v.ExpiresAt.Sub(measured)}
		return nil
	})
	if err != nil {
		return nil, storeError("claim email", err)
	}
	return message, nil
}
func databaseNow(tx *gorm.DB) (time.Time, error) {
	if tx.Dialector.Name() == "sqlite" {
		var value string
		err := tx.Raw("SELECT strftime('%Y-%m-%dT%H:%M:%fZ','now')").Row().Scan(&value)
		if err != nil {
			return time.Time{}, err
		}
		return time.Parse(time.RFC3339Nano, value)
	}
	var now time.Time
	err := tx.Raw("SELECT clock_timestamp()").Row().Scan(&now)
	return now, err
}
func restoreDelivery(row outboxRow) (domain.EmailDelivery, error) {
	return domain.RestoreDelivery(domain.DeliverySnapshot{ID: row.ID, State: domain.DeliveryState(row.State), Attempts: row.Attempts, AvailableAt: row.AvailableAt, ExpiresAt: row.ExpiresAt, LockedUntil: row.LockedUntil})
}

// transition keeps lease fencing in the database and business state decisions in the domain.
// transition 将租约保护保留在数据库，将业务状态判断交给领域。
func (s *Store) transition(ctx context.Context, id string, attempt int, apply func(*domain.EmailDelivery, time.Time) error) (domain.DeliveryState, error) {
	if s == nil || s.db == nil || ctx == nil || id == "" || attempt < 1 {
		return "", application.ErrInvalidCommand
	}
	var state domain.DeliveryState
	err := s.within(ctx, func(tx *gorm.DB) error {
		var row outboxRow
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id=?", id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return domain.ErrLeaseLost
			}
			return err
		}
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		d, err := restoreDelivery(row)
		if err != nil {
			return err
		}
		if err := apply(&d, now); err != nil {
			return err
		}
		v := d.Snapshot()
		updates := map[string]any{"state": v.State, "available_at": v.AvailableAt, "locked_until": v.LockedUntil}
		if v.State == domain.Sent || v.State == domain.Failed {
			updates["ciphertext"] = ""
		}
		q := tx.Model(&outboxRow{})
		if tx.Dialector.Name() == "sqlite" {
			q = q.Where("id=? AND state='sending' AND attempts=? AND locked_until>?", id, attempt, now)
		} else {
			q = q.Where("id=? AND state='sending' AND attempts=? AND locked_until>clock_timestamp()", id, attempt)
		}
		r := q.Updates(updates)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected != 1 {
			return domain.ErrLeaseLost
		}
		state = v.State
		return nil
	})
	return state, storeError("transition email", err)
}

// Complete acknowledges only the same live attempt after SMTP accepted DATA.
// Complete 仅在 SMTP 接受 DATA 后确认相同的有效尝试。
func (s *Store) Complete(ctx context.Context, id string, attempt int) error {
	_, err := s.transition(ctx, id, attempt, func(d *domain.EmailDelivery, now time.Time) error { return d.Complete(attempt, now) })
	return err
}

// Retry schedules a retry or marks terminal failure according to the domain policy.
// Retry 按领域策略安排重试或标记终止失败。
func (s *Store) Retry(ctx context.Context, id string, attempt int, delay time.Duration) (application.RetryResult, error) {
	if delay < time.Microsecond {
		return "", application.ErrInvalidCommand
	}
	state, err := s.transition(ctx, id, attempt, func(d *domain.EmailDelivery, now time.Time) error { return d.Retry(attempt, now, delay) })
	if err != nil {
		return "", err
	}
	if state == domain.Failed {
		return application.RetryTerminal, nil
	}
	return application.RetryScheduled, nil
}

// Sweep terminates a bounded expired or exhausted batch while retaining live in-flight deliveries.
// Sweep 终止有界的过期或耗尽批次，同时保留仍在有效租约中的投递。
func (s *Store) Sweep(ctx context.Context, limit int) (int64, error) {
	if s == nil || s.db == nil || ctx == nil || limit < 1 {
		return 0, application.ErrInvalidCommand
	}
	if limit > application.MaxSweepBatch {
		limit = application.MaxSweepBatch
	}
	var count int64
	err := s.within(ctx, func(tx *gorm.DB) error {
		var rows []outboxRow
		now, err := databaseNow(tx)
		if err != nil {
			return err
		}
		if tx.Dialector.Name() == "sqlite" {
			err = tx.Where("(state='pending' AND (expires_at<=? OR attempts>=?)) OR (state='sending' AND locked_until<=? AND (expires_at<=? OR attempts>=?))", now, domain.MaxDeliveryAttempts, now, now, domain.MaxDeliveryAttempts).Order("expires_at,created_at,id").Limit(limit).Find(&rows).Error
		} else {
			err = tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).Where(`(state='pending' AND (expires_at<=clock_timestamp() OR attempts>=?)) OR (state='sending' AND locked_until<=clock_timestamp() AND (expires_at<=clock_timestamp() OR attempts>=?))`, domain.MaxDeliveryAttempts, domain.MaxDeliveryAttempts).Order("expires_at,created_at,id").Limit(limit).Find(&rows).Error
		}
		if err != nil {
			return err
		}
		now, err = databaseNow(tx)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(rows))
		for _, row := range rows {
			delivery, err := restoreDelivery(row)
			if err != nil {
				return err
			}
			if err := delivery.Expire(now); err != nil {
				return err
			}
			ids = append(ids, row.ID)
		}
		if len(ids) == 0 {
			return nil
		}
		result := tx.Model(&outboxRow{}).Where("id IN ?", ids).Updates(map[string]any{"state": domain.Failed, "ciphertext": "", "locked_until": nil})
		if result.Error != nil {
			return result.Error
		}
		count = result.RowsAffected
		return nil
	})
	if err != nil {
		return 0, storeError("sweep email", err)
	}
	return count, nil
}

// Stats reads queue counts and due-pending age using the selected database's clock.
// Stats 使用所选数据库时钟读取队列计数和已到期待发时长。
func (s *Store) Stats(ctx context.Context) (application.OutboxStats, error) {
	if s == nil || s.db == nil || ctx == nil {
		return application.OutboxStats{}, application.ErrInvalidConfiguration
	}
	if s.db.Dialector.Name() == "sqlite" {
		var stats application.OutboxStats
		var age int64
		err := s.db.WithContext(ctx).Raw(`SELECT
 (SELECT COUNT(*) FROM email_outbox WHERE state='pending'),
 (SELECT COUNT(*) FROM email_outbox WHERE state='sending'),
 (SELECT COUNT(*) FROM email_outbox WHERE state='failed'),
 COALESCE((SELECT CAST(MAX(0,(julianday('now')-julianday(MIN(available_at)))*86400000) AS INTEGER) FROM email_outbox WHERE state='pending'),0)`).Row().Scan(&stats.Pending, &stats.Sending, &stats.Failed, &age)
		stats.OldestPendingAge = time.Duration(age) * time.Millisecond
		return stats, storeError("read outbox stats", err)
	}
	var stats application.OutboxStats
	var oldestPendingAgeMS int64
	err := s.db.WithContext(ctx).Raw(`SELECT
		(SELECT COUNT(*) FROM email_outbox WHERE state = 'pending'),
		(SELECT COUNT(*) FROM email_outbox WHERE state = 'sending'),
		(SELECT COUNT(*) FROM email_outbox WHERE state = 'failed'),
		COALESCE((SELECT FLOOR(EXTRACT(EPOCH FROM GREATEST(interval '0', clock_timestamp() - MIN(available_at))) * 1000)::bigint
			FROM email_outbox WHERE state = 'pending'), 0)`).Row().Scan(&stats.Pending, &stats.Sending, &stats.Failed, &oldestPendingAgeMS)
	if err != nil {
		return application.OutboxStats{}, storeError("read outbox stats", err)
	}
	stats.OldestPendingAge = time.Duration(oldestPendingAgeMS) * time.Millisecond
	return stats, nil
}

func storeError(operation string, err error) error {
	if err == nil || errors.Is(err, domain.ErrLeaseLost) || errors.Is(err, domain.ErrInvalidEmailCommand) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return fmt.Errorf("%w: %s: %w", application.ErrUnavailable, operation, err)
}
