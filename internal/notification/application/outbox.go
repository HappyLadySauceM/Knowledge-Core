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
	err := s.work.Within(ctx, func(tx Transaction) error { var err error; out, err = tx.Deliveries.Claim(ctx); return err })
	if err != nil {
		return nil, err
	}
	return out, nil
}
func (s *TransactionalOutbox) Complete(ctx context.Context, id string, attempt int) error {
	return s.work.Within(ctx, func(tx Transaction) error { return tx.Deliveries.Complete(ctx, id, attempt) })
}
func (s *TransactionalOutbox) Retry(ctx context.Context, id string, attempt int, delay time.Duration) (RetryResult, error) {
	var out RetryResult
	err := s.work.Within(ctx, func(tx Transaction) error {
		var err error
		out, err = tx.Deliveries.Retry(ctx, id, attempt, delay)
		return err
	})
	if err != nil {
		return "", err
	}
	return out, err
}
func (s *TransactionalOutbox) Sweep(ctx context.Context, limit int) (int64, error) {
	var out int64
	err := s.work.Within(ctx, func(tx Transaction) error { var err error; out, err = tx.Deliveries.Sweep(ctx, limit); return err })
	if err != nil {
		return 0, err
	}
	return out, nil
}
func (s *TransactionalOutbox) Stats(ctx context.Context) (OutboxStats, error) {
	var out OutboxStats
	err := s.work.Within(ctx, func(tx Transaction) error { var err error; out, err = tx.Deliveries.Stats(ctx); return err })
	if err != nil {
		return OutboxStats{}, err
	}
	return out, err
}
