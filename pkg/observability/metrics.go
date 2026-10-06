package observability

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

// NotificationSnapshot is a technical copy of queue counts, free of context-owned DTOs.
// NotificationSnapshot 是队列计数的技术副本，不依赖业务上下文 DTO。
type NotificationSnapshot struct {
	Pending, Sending, Failed int64
	OldestPendingAge         time.Duration
	RefreshedAt              time.Time
}

// Metrics owns instruments and an atomically published last-successful snapshot.
// Metrics 管理指标及原子发布的最近成功快照。
type Metrics struct {
	requests       metric.Int64Counter
	duration       metric.Float64Histogram
	inflight       metric.Int64UpDownCounter
	delivery       metric.Int64Counter
	terminal       metric.Int64Counter
	refreshFailure metric.Int64Counter
	snapshot       atomic.Pointer[NotificationSnapshot]
}

// NewMetrics registers bounded dimensions; identifiers are never time-series labels.
// NewMetrics 注册有限维度，标识符不会成为时间序列标签。
func NewMetrics(provider metric.MeterProvider) (*Metrics, error) {
	meter := provider.Meter("knowledge-core")
	m := &Metrics{}
	var err error
	m.requests, err = meter.Int64Counter("knowledge_core_http_requests")
	if err != nil {
		return nil, err
	}
	m.duration, err = meter.Float64Histogram("knowledge_core_http_request_duration", metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10))
	if err != nil {
		return nil, err
	}
	m.inflight, err = meter.Int64UpDownCounter("knowledge_core_http_requests_in_flight")
	if err != nil {
		return nil, err
	}
	m.delivery, err = meter.Int64Counter("knowledge_core_notification_delivery_attempts")
	if err != nil {
		return nil, err
	}
	m.terminal, err = meter.Int64Counter("knowledge_core_notification_terminal_failures")
	if err != nil {
		return nil, err
	}
	m.refreshFailure, err = meter.Int64Counter("knowledge_core_notification_outbox_stats_refresh_failures")
	if err != nil {
		return nil, err
	}
	states, operationErr := meter.Int64ObservableGauge("knowledge_core_notification_outbox_messages")
	if operationErr != nil {
		return nil, operationErr
	}
	age, operationErr := meter.Float64ObservableGauge("knowledge_core_notification_outbox_oldest_pending_age", metric.WithUnit("s"))
	if operationErr != nil {
		return nil, operationErr
	}
	last, operationErr := meter.Float64ObservableGauge("knowledge_core_notification_outbox_stats_last_success_timestamp", metric.WithUnit("s"))
	if operationErr != nil {
		return nil, operationErr
	}
	_, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		v := m.snapshot.Load()
		if v == nil {
			return nil
		}
		for state, count := range map[string]int64{"pending": v.Pending, "sending": v.Sending, "failed": v.Failed} {
			o.ObserveInt64(states, count, metric.WithAttributes(attribute.String("state", state)))
		}
		o.ObserveFloat64(age, max(0, v.OldestPendingAge.Seconds()))
		o.ObserveFloat64(last, float64(v.RefreshedAt.Unix()))
		return nil
	}, states, age, last)
	return m, err
}

// BeginHTTP increments the in-flight gauge for an admitted request.
// BeginHTTP 增加已进入请求的在途计数。
func (m *Metrics) BeginHTTP(ctx context.Context) { m.inflight.Add(ctx, 1) }

// EndHTTP balances in-flight counts and records template/method/status measurements with exemplars.
// EndHTTP 平衡在途计数，并按模板、方法、状态记录含 exemplar 的指标。
func (m *Metrics) EndHTTP(ctx context.Context, method, route string, status int, elapsed time.Duration) {
	m.inflight.Add(ctx, -1)
	switch method {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "TRACE":
	default:
		method = "OTHER"
	}
	if route == "" {
		route = "unmatched"
	}
	attrs := metric.WithAttributes(attribute.String("method", method), attribute.String("route", route), attribute.String("status", strconv.Itoa(status)))
	m.requests.Add(ctx, 1, attrs)
	m.duration.Record(ctx, elapsed.Seconds(), attrs)
}

// Delivery counts only success/failure outcomes and retains the attempt context for exemplars.
// Delivery 仅统计成功或失败结果，保留尝试上下文供 exemplar 使用。
func (m *Metrics) Delivery(ctx context.Context, outcome string) {
	if outcome == "success" || outcome == "failure" {
		m.delivery.Add(ctx, 1, metric.WithAttributes(attribute.String("outcome", outcome)))
	}
}

// Terminal counts positive terminal transitions; worker batches are bounded.
// Terminal 统计正数终态转换；worker 批次有界。
func (m *Metrics) Terminal(ctx context.Context, count uint64) {
	if count > 0 {
		m.terminal.Add(ctx, int64(count))
	}
}

// Snapshot atomically replaces the copied last-successful queue snapshot.
// Snapshot 原子替换最近成功的队列快照副本。
func (m *Metrics) Snapshot(v NotificationSnapshot) { m.snapshot.Store(&v) }

// RefreshFailure increments failures without overwriting the last-successful snapshot.
// RefreshFailure 增加失败计数，不覆盖最近成功快照。
func (m *Metrics) RefreshFailure(ctx context.Context) { m.refreshFailure.Add(ctx, 1) }

// ObservePool reports connection-pool facts without performing database queries.
// ObservePool 上报连接池事实，不执行数据库查询。
func (r *Runtime) ObservePool(pool *sql.DB) error {
	if pool == nil {
		return errors.New("database pool is required")
	}
	meter := r.Meters.Meter("knowledge-core")
	conns, err := meter.Int64ObservableGauge("knowledge_core_db_pool_connections")
	if err != nil {
		return err
	}
	waits, err := meter.Int64ObservableCounter("knowledge_core_db_pool_waits")
	if err != nil {
		return err
	}
	_, err = meter.RegisterCallback(func(ctx context.Context, o metric.Observer) error {
		s := pool.Stats()
		o.ObserveInt64(conns, int64(s.InUse), metric.WithAttributes(attribute.String("state", "in_use")))
		o.ObserveInt64(conns, int64(s.Idle), metric.WithAttributes(attribute.String("state", "idle")))
		o.ObserveInt64(waits, s.WaitCount)
		return nil
	}, conns, waits)
	return err
}
