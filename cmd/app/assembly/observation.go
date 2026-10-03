package assembly

import (
	"context"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// NotificationObserver translates business observations to technical instruments at assembly time.
// NotificationObserver 在装配时将业务观测转换为技术指标。
type NotificationObserver struct{ Runtime *observability.Runtime }

func (o NotificationObserver) RecordDelivery(ctx context.Context, v application.DeliveryOutcome) {
	o.Runtime.Metrics().Delivery(ctx, string(v))
}
func (o NotificationObserver) RecordTerminalFailures(ctx context.Context, n uint64) {
	o.Runtime.Metrics().Terminal(ctx, n)
}
func (o NotificationObserver) RecordOutboxStats(ctx context.Context, v application.OutboxStats, at time.Time) {
	o.Runtime.Metrics().Snapshot(observability.NotificationSnapshot{Pending: v.Pending, Sending: v.Sending, Failed: v.Failed, OldestPendingAge: v.OldestPendingAge, RefreshedAt: at})
}
func (o NotificationObserver) RecordOutboxStatsFailure(ctx context.Context) {
	o.Runtime.Metrics().RefreshFailure(ctx)
}
func (o NotificationObserver) Start(ctx context.Context, op string) (context.Context, func(error)) {
	return o.Runtime.Scope("notification").Start(ctx, op)
}
func (o NotificationObserver) StartDelivery(ctx context.Context, v application.OutboxMessage) (context.Context, func(error)) {
	ctx, end := o.Runtime.StartDelivery(ctx, observability.Source{Traceparent: v.Traceparent, Tracestate: v.Tracestate, RequestID: v.RequestID})
	trace.SpanFromContext(ctx).SetAttributes(attribute.String("messaging.message.id", v.ID), attribute.Int("delivery.attempt", v.Attempts))
	return ctx, end
}

type observedQueue struct {
	queue   contracts.EmailQueue
	runtime *observability.Runtime
}

// Enqueue starts a producer span; the bound queue persists its context in the same business transaction.
// Enqueue 创建生产者追踪；绑定队列在同一业务事务中持久化其上下文。
func (q observedQueue) Enqueue(ctx context.Context, v contracts.PreparedEmail) (err error) {
	ctx, end := q.runtime.Start(ctx, "notification.enqueue", trace.SpanKindProducer)
	defer func() { end(err) }()
	return q.queue.Enqueue(ctx, v)
}
func bindQueue(queue contracts.EmailQueue, runtime *observability.Runtime) contracts.EmailQueue {
	if runtime == nil {
		return queue
	}
	return observedQueue{queue, runtime}
}
