// Package infrastructure provides PostgreSQL outbox and SMTP adapters.
// Package infrastructure 提供 PostgreSQL 发件箱与 SMTP 适配器。
package infrastructure

import (
	"context"
	"database/sql"
	"errors"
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

// Store persists and claims email delivery rows from the shared PostgreSQL outbox.
// Store 负责持久化并认领 PostgreSQL 共享发件箱中的邮件任务。
type Store struct{ db *gorm.DB }

// NewStore creates the outbox adapter backed by the application's PostgreSQL connection.
// NewStore 使用应用程序的 PostgreSQL 连接创建发件箱适配器。
func NewStore(db *gorm.DB) *Store { return &Store{db: db} }

type outboxRow struct {
	ID          string `gorm:"primaryKey;type:uuid"`
	Recipient   string
	Subject     string
	Ciphertext  string
	State       string
	Attempts    int
	AvailableAt time.Time
	LockedUntil *time.Time
	ExpiresAt   time.Time
	CreatedAt   time.Time
}

func (outboxRow) TableName() string { return "email_outbox" }

// Append inserts a prepared email through the caller's transaction so business state and notification intent commit together.
// Append 使用调用方事务写入准备好的邮件，使业务状态与通知意图一同提交。
func (s *Store) Append(ctx context.Context, tx *gorm.DB, message application.PreparedEmail) error {
	if s == nil || s.db == nil || tx == nil || ctx == nil || message.ID == "" || message.Recipient == "" || message.Subject == "" || message.Ciphertext == "" || message.AvailableAt.IsZero() || !message.ExpiresAt.After(message.AvailableAt) {
		return errors.New("invalid transactional email outbox append")
	}
	row := outboxRow{ID: message.ID, Recipient: message.Recipient, Subject: message.Subject, Ciphertext: message.Ciphertext, State: "pending", AvailableAt: message.AvailableAt.UTC(), ExpiresAt: message.ExpiresAt.UTC(), CreatedAt: time.Now().UTC()}
	return tx.WithContext(ctx).Create(&row).Error
}

// Claim leases the oldest available, non-expired email using PostgreSQL time and SKIP LOCKED.
// Claim 使用 PostgreSQL 时钟与 SKIP LOCKED 租用最早的未过期邮件。
func (s *Store) Claim(ctx context.Context) (*application.OutboxMessage, error) {
	if s == nil || s.db == nil || ctx == nil {
		return nil, errors.New("notification outbox is not initialized")
	}
	var message *application.OutboxMessage
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var row outboxRow
		err := tx.Clauses(clause.Locking{Strength: "UPDATE", Options: "SKIP LOCKED"}).
			Where(`attempts < ? AND expires_at > statement_timestamp() AND
				((state = 'pending' AND available_at <= statement_timestamp()) OR
				 (state = 'sending' AND locked_until <= statement_timestamp()))`, maxDeliveryTries).
			Order("available_at, created_at, id").First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		var lease struct {
			Attempts         int
			LeaseRemainingMS int64
			ExpiresInMS      int64
		}
		result := tx.Raw(`UPDATE email_outbox
			SET state = 'sending', attempts = attempts + 1,
				locked_until = clock_timestamp() + (? * interval '1 second')
			WHERE id = ? AND attempts = ? AND expires_at > statement_timestamp() AND
				((state = 'pending' AND available_at <= statement_timestamp()) OR
				 (state = 'sending' AND locked_until <= statement_timestamp()))
			RETURNING attempts,
				GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (locked_until - clock_timestamp())) * 1000))::bigint,
				GREATEST(0, FLOOR(EXTRACT(EPOCH FROM (expires_at - clock_timestamp())) * 1000))::bigint`, int64(claimLease/time.Second), row.ID, row.Attempts).Row()
		if err := result.Scan(&lease.Attempts, &lease.LeaseRemainingMS, &lease.ExpiresInMS); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return nil
			}
			return err
		}
		message = &application.OutboxMessage{
			ID: row.ID, Recipient: row.Recipient, Subject: row.Subject, Ciphertext: row.Ciphertext,
			LeaseRemaining: time.Duration(lease.LeaseRemainingMS) * time.Millisecond,
			ExpiresIn:      time.Duration(lease.ExpiresInMS) * time.Millisecond,
			Attempts:       lease.Attempts,
		}
		return nil
	})
	return message, err
}

// Complete acknowledges a successful SMTP DATA response only while the same attempt still owns a live lease.
// Complete 只有在相同投递尝试仍持有有效租约时才确认 SMTP DATA 成功。
func (s *Store) Complete(ctx context.Context, id string, attempt int) error {
	if s == nil || s.db == nil || ctx == nil || id == "" || attempt < 1 {
		return errors.New("invalid notification completion")
	}
	result := s.db.WithContext(ctx).Exec(`UPDATE email_outbox SET state = 'sent', ciphertext = '', locked_until = NULL
		WHERE id = ? AND state = 'sending' AND attempts = ? AND locked_until > statement_timestamp()`, id, attempt)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return domain.ErrLeaseLost
	}
	return nil
}

// Retry reschedules a failed send only when the caller still owns that specific live attempt.
// Retry 仅允许当前租约持有者重新安排该次失败投递。
func (s *Store) Retry(ctx context.Context, id string, attempt int, delay time.Duration) (application.RetryResult, error) {
	if s == nil || s.db == nil || ctx == nil || id == "" || attempt < 1 || delay < time.Microsecond {
		return "", errors.New("invalid notification retry")
	}
	var state string
	err := s.db.WithContext(ctx).Raw(`WITH retry_time AS (
			SELECT statement_timestamp() AS db_now, statement_timestamp() + (? * interval '1 microsecond') AS next_at
		)
		UPDATE email_outbox AS outbox SET
			state = CASE WHEN attempts >= ? OR retry_time.db_now >= expires_at OR retry_time.next_at >= expires_at THEN 'failed' ELSE 'pending' END,
			ciphertext = CASE WHEN attempts >= ? OR retry_time.db_now >= expires_at OR retry_time.next_at >= expires_at THEN '' ELSE ciphertext END,
			available_at = CASE WHEN attempts >= ? OR retry_time.db_now >= expires_at OR retry_time.next_at >= expires_at THEN available_at ELSE retry_time.next_at END,
			locked_until = NULL
		FROM retry_time
		WHERE id = ? AND state = 'sending' AND attempts = ? AND locked_until > retry_time.db_now
		RETURNING state`,
		int64(delay/time.Microsecond), maxDeliveryTries, maxDeliveryTries, maxDeliveryTries, id, attempt).Row().Scan(&state)
	if errors.Is(err, sql.ErrNoRows) {
		return "", domain.ErrLeaseLost
	}
	if err != nil {
		return "", err
	}
	switch state {
	case "failed":
		return application.RetryTerminal, nil
	case "pending":
		return application.RetryScheduled, nil
	default:
		return "", errors.New("notification retry returned an invalid state")
	}
}

// Sweep clears expired pending payloads and sending rows whose leases ended without another attempt available.
// Sweep 清除过期待发送内容，以及租约结束且无法再尝试的发送中任务。
func (s *Store) Sweep(ctx context.Context, limit int) (int64, error) {
	if s == nil || s.db == nil || ctx == nil || limit < 1 {
		return 0, errors.New("invalid notification outbox sweep")
	}
	if limit > application.MaxSweepBatch {
		limit = application.MaxSweepBatch
	}
	result := s.db.WithContext(ctx).Exec(`WITH expired AS (
			SELECT id FROM email_outbox
			WHERE (state = 'pending' AND expires_at <= statement_timestamp()) OR
				(state = 'sending' AND locked_until <= statement_timestamp() AND
				 (expires_at <= statement_timestamp() OR attempts >= ?))
			ORDER BY expires_at, created_at, id
			FOR UPDATE SKIP LOCKED
			LIMIT ?
		)
		UPDATE email_outbox AS outbox SET state = 'failed', ciphertext = '', locked_until = NULL
		FROM expired WHERE outbox.id = expired.id`, maxDeliveryTries, limit)
	return result.RowsAffected, result.Error
}

// Stats reads queue counts and due-pending age using the PostgreSQL clock.
// Stats 使用 PostgreSQL 时钟读取队列计数和已到期待发时长。
func (s *Store) Stats(ctx context.Context) (application.OutboxStats, error) {
	if s == nil || s.db == nil || ctx == nil {
		return application.OutboxStats{}, errors.New("notification outbox is not initialized")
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
		return application.OutboxStats{}, err
	}
	stats.OldestPendingAge = time.Duration(oldestPendingAgeMS) * time.Millisecond
	return stats, nil
}
