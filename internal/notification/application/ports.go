// Package application coordinates notification composition and delivery.
// Package application 编排通知内容生成与投递。
package application

import (
	"context"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
)

type TemplateID = contracts.TemplateID
type EmailCommand = contracts.EmailCommand
type PreparedEmail = contracts.PreparedEmail
type OutboxMessage struct {
	ID, Recipient, Subject, Ciphertext string
	Traceparent, Tracestate, RequestID string
	LeaseRemaining, ExpiresIn          time.Duration
	Attempts                           int
}

// MaxSweepBatch is the largest number of expired or exhausted rows one cleanup operation may update.
// MaxSweepBatch 是单次清理最多可更新的过期或耗尽记录数。
const MaxSweepBatch = 100

// WorkerConfig bounds the notification worker's concurrent SMTP work and timeouts.
// WorkerConfig 限制通知 worker 的 SMTP 并发量和处理时限。
type WorkerConfig struct {
	WorkerCount  int
	PollInterval time.Duration
	SendTimeout  time.Duration
}

// OutboxStats contains low-cardinality counts and age for operational monitoring.
// OutboxStats 保存用于运行监控的低基数状态计数和积压时长。
type OutboxStats struct {
	Pending, Sending, Failed int64
	OldestPendingAge         time.Duration
}

// DeliveryOutcome identifies a single delivery attempt result without exposing message data.
// DeliveryOutcome 标识单次投递尝试结果，不包含邮件数据。
type DeliveryOutcome string

const (
	DeliverySucceeded DeliveryOutcome = "success"
	DeliveryFailed    DeliveryOutcome = "failure"
)

// RetryResult describes whether a failed delivery was rescheduled or exhausted.
// RetryResult 描述失败投递已重新排期还是达到终止状态。
type RetryResult string

const (
	RetryScheduled RetryResult = "scheduled"
	RetryTerminal  RetryResult = "terminal"
)

// WorkerObserver receives delivery and outbox snapshots from concurrent workers.
// WorkerObserver 接收并发 worker 上报的投递结果与发件箱快照。
type WorkerObserver interface {
	RecordDelivery(context.Context, DeliveryOutcome)
	RecordTerminalFailures(context.Context, uint64)
	RecordOutboxStats(context.Context, OutboxStats, time.Time)
	RecordOutboxStatsFailure(context.Context)
}

const (
	TemplateEmailVerification  = contracts.TemplateEmailVerification
	TemplatePasswordReset      = contracts.TemplatePasswordReset
	TemplateOrganizationInvite = contracts.TemplateOrganizationInvite
)

// EmailPreparer renders an allow-listed template and protects its body for storage.
// EmailPreparer 渲染白名单模板并加密正文以供持久化。
type EmailPreparer interface {
	Prepare(context.Context, EmailCommand) (PreparedEmail, error)
}

// OutboxStore provides atomic queue state transitions for delivery workers.
// OutboxStore 为投递 worker 提供原子队列状态转换。
type OutboxStore interface {
	Claim(context.Context) (*OutboxMessage, error)
	Complete(context.Context, string, int) error
	Retry(context.Context, string, int, time.Duration) (RetryResult, error)
	Sweep(context.Context, int) (int64, error)
	Stats(context.Context) (OutboxStats, error)
}

// Transaction contains delivery ports bound to one notification transaction.
// Transaction 包含绑定同一个通知事务的投递端口。
type Transaction struct{ Deliveries OutboxStore }
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}

// EmailTransport sends one rendered plain-text email with a bounded deadline.
// EmailTransport 在有界期限内发送一封已渲染的纯文本邮件。
type EmailTransport interface {
	Send(context.Context, string, string, string) error
}

// DeliveryTracer observes attempts through standard-library types only.
// DeliveryTracer 仅通过标准库类型观测投递尝试。
type DeliveryTracer interface {
	StartDelivery(context.Context, OutboxMessage) (context.Context, func(error))
}
