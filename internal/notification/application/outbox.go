package application

import (
	"context"
	"time"
)

// TransactionalOutbox executes each worker state operation through an explicit unit of work.
// TransactionalOutbox 通过显式工作单元执行 worker 的每个状态操作。
type TransactionalOutbox struct{ work UnitOfWork }

// NewTransactionalOutbox requires a transaction adapter; SMTP is never executed inside it.
// NewTransactionalOutbox 接收事务适配器；SMTP 不在其事务内执行。
func NewTransactionalOutbox(work UnitOfWork) *TransactionalOutbox {
	return &TransactionalOutbox{work: work}
}
func (s *TransactionalOutbox) Claim(ctx context.Context) (*OutboxMessage, error) {
	var out *OutboxMessage
	e := s.work.Within(ctx, func(tx Transaction) error { var e error; out, e = tx.Deliveries.Claim(ctx); return e })
	if e != nil {
		return nil, e
	}
	return out, nil
}
func (s *TransactionalOutbox) Complete(ctx context.Context, id string, attempt int) error {
	return s.work.Within(ctx, func(tx Transaction) error { return tx.Deliveries.Complete(ctx, id, attempt) })
}
func (s *TransactionalOutbox) Retry(ctx context.Context, id string, attempt int, delay time.Duration) (RetryResult, error) {
	var out RetryResult
	e := s.work.Within(ctx, func(tx Transaction) error {
		var e error
		out, e = tx.Deliveries.Retry(ctx, id, attempt, delay)
		return e
	})
	return out, e
}
func (s *TransactionalOutbox) Sweep(ctx context.Context, limit int) (int64, error) {
	var out int64
	e := s.work.Within(ctx, func(tx Transaction) error { var e error; out, e = tx.Deliveries.Sweep(ctx, limit); return e })
	if e != nil {
		return 0, e
	}
	return out, nil
}
func (s *TransactionalOutbox) Stats(ctx context.Context) (OutboxStats, error) {
	var out OutboxStats
	e := s.work.Within(ctx, func(tx Transaction) error { var e error; out, e = tx.Deliveries.Stats(ctx); return e })
	return out, e
}
