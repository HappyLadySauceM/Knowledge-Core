package observability

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/pkg/ephemeral"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

type temporaryStore struct {
	ephemeral.Store
	backend      string
	operations   metric.Int64Counter
	registration metric.Registration
	closeOnce    sync.Once
	closeErr     error
}

// InstrumentEphemeral records fixed operation/outcome dimensions for either backend, never keys or values.
// InstrumentEphemeral 为两种后端记录固定的操作及结果维度，绝不记录键或值。
// Only Memory reports retained entries and configured capacity; Close unregisters its callback and closes the store.
// 仅 Memory 上报保留条目与配置容量；Close 注销回调并关闭存储。
func (r *Runtime) InstrumentEphemeral(store ephemeral.Store) (ephemeral.Store, error) {
	if r == nil || r.Meters == nil || store == nil {
		return nil, errors.New("temporary store telemetry dependencies are required")
	}
	backend := ""
	switch value := store.(type) {
	case *ephemeral.Memory:
		if value == nil {
			return nil, errors.New("temporary state store is required")
		}
		backend = "memory"
	case *ephemeral.Redis:
		if value == nil {
			return nil, errors.New("temporary state store is required")
		}
		backend = "redis"
	default:
		return nil, errors.New("unsupported temporary state backend")
	}
	meter := r.Meters.Meter("knowledge-core")
	operations, err := meter.Int64Counter("knowledge_core_temporary_state_operations")
	if err != nil {
		return nil, err
	}
	observed := &temporaryStore{Store: store, backend: backend, operations: operations}
	if memory, ok := store.(*ephemeral.Memory); ok {
		entries, err := meter.Int64ObservableGauge("knowledge_core_temporary_state_entries")
		if err != nil {
			return nil, err
		}
		capacity, err := meter.Int64ObservableGauge("knowledge_core_temporary_state_capacity")
		if err != nil {
			return nil, err
		}
		observed.registration, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
			retained, limit := memory.Usage()
			attrs := metric.WithAttributes(attribute.String("backend", "memory"))
			o.ObserveInt64(entries, int64(retained), attrs)
			o.ObserveInt64(capacity, int64(limit), attrs)
			return nil
		}, entries, capacity)
		if err != nil {
			return nil, err
		}
	}
	return observed, nil
}

func (s *temporaryStore) record(ctx context.Context, operation string, allowed bool, err error) {
	outcome := "success"
	switch {
	case errors.Is(err, ephemeral.ErrMissing):
		outcome = "missing"
	case errors.Is(err, ephemeral.ErrCapacity):
		outcome = "capacity"
	case errors.Is(err, ephemeral.ErrInvalid):
		outcome = "invalid"
	case errors.Is(err, ephemeral.ErrClosed):
		outcome = "closed"
	case errors.Is(err, ephemeral.ErrType):
		outcome = "type_mismatch"
	case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		outcome = "canceled"
	case err != nil:
		outcome = "failure"
	case operation == "allow" && !allowed:
		outcome = "denied"
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.operations.Add(ctx, 1, metric.WithAttributes(attribute.String("backend", s.backend), attribute.String("operation", operation), attribute.String("outcome", outcome)))
}
func (s *temporaryStore) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	err := s.Store.Set(ctx, key, value, ttl)
	s.record(ctx, "set", true, err)
	return err
}
func (s *temporaryStore) Take(ctx context.Context, key string) (string, error) {
	value, err := s.Store.Take(ctx, key)
	s.record(ctx, "take", true, err)
	return value, err
}
func (s *temporaryStore) Allow(ctx context.Context, counters []ephemeral.Counter) (bool, error) {
	allowed, err := s.Store.Allow(ctx, counters)
	s.record(ctx, "allow", allowed, err)
	return allowed, err
}
func (s *temporaryStore) AllowDelay(ctx context.Context, c []ephemeral.Counter) (time.Duration, error) {
	delay, e := s.Store.AllowDelay(ctx, c)
	s.record(ctx, "allow", delay == 0, e)
	return delay, e
}
func (s *temporaryStore) Ping(ctx context.Context) error {
	err := s.Store.Ping(ctx)
	s.record(ctx, "ping", true, err)
	return err
}
func (s *temporaryStore) Close() error {
	s.closeOnce.Do(func() {
		s.closeErr = s.Store.Close()
		if s.registration != nil {
			s.closeErr = errors.Join(s.closeErr, s.registration.Unregister())
		}
		s.record(context.Background(), "close", true, s.closeErr)
	})
	return s.closeErr
}
