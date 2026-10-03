// Package infrastructure provides PostgreSQL outbox, SMTP, and metrics adapters.
// Package infrastructure 提供 PostgreSQL 发件箱、SMTP 和指标适配器。
package infrastructure

import (
	"net/http"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics exposes notification-only Prometheus metrics through a private listener.
// Metrics 通过私有监听器暴露仅包含通知上下文的 Prometheus 指标。
type Metrics struct {
	registry        *prometheus.Registry
	outboxMessages  *prometheus.GaugeVec
	oldestPending   prometheus.Gauge
	lastRefresh     prometheus.Gauge
	refreshFailure  prometheus.Counter
	deliveryResult  *prometheus.CounterVec
	terminalFailure prometheus.Counter
}

// NewMetrics creates an isolated registry without process-wide or Go runtime collectors.
// NewMetrics 创建独立指标注册表，不包含进程级或 Go 运行时采集器。
func NewMetrics() (*Metrics, error) {
	metrics := &Metrics{
		registry: prometheus.NewRegistry(),
		outboxMessages: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "outbox_messages",
			Help:      "Current notification outbox messages by state.",
		}, []string{"state"}),
		oldestPending: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "outbox_oldest_pending_age_seconds",
			Help:      "Age of the oldest due pending notification outbox message in seconds.",
		}),
		lastRefresh: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "outbox_stats_last_success_timestamp_seconds",
			Help:      "Unix timestamp of the latest successful notification outbox snapshot.",
		}),
		refreshFailure: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "outbox_stats_refresh_failures_total",
			Help:      "Total number of failed notification outbox snapshot refreshes.",
		}),
		deliveryResult: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "delivery_attempts_total",
			Help:      "Total number of notification delivery attempts by result.",
		}, []string{"outcome"}),
		terminalFailure: prometheus.NewCounter(prometheus.CounterOpts{
			Namespace: "knowledge_core",
			Subsystem: "notification",
			Name:      "terminal_failures_total",
			Help:      "Total number of notification messages that exhausted delivery or expiry limits.",
		}),
	}
	collectors := []prometheus.Collector{
		metrics.outboxMessages, metrics.oldestPending, metrics.lastRefresh,
		metrics.refreshFailure, metrics.deliveryResult, metrics.terminalFailure,
	}
	for _, collector := range collectors {
		if err := metrics.registry.Register(collector); err != nil {
			return nil, err
		}
	}
	for _, state := range []string{"pending", "sending", "failed"} {
		metrics.outboxMessages.WithLabelValues(state).Set(0)
	}
	for _, result := range []string{string(application.DeliverySucceeded), string(application.DeliveryFailed)} {
		metrics.deliveryResult.WithLabelValues(result).Add(0)
	}
	return metrics, nil
}

// Handler returns the Prometheus exposition handler for this isolated registry.
// Handler 返回此独立注册表对应的 Prometheus 指标处理器。
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// RecordDelivery increments the counter for one completed SMTP attempt.
// RecordDelivery 增加一次已完成 SMTP 投递尝试的对应计数。
func (m *Metrics) RecordDelivery(outcome application.DeliveryOutcome) {
	if m == nil || (outcome != application.DeliverySucceeded && outcome != application.DeliveryFailed) {
		return
	}
	m.deliveryResult.WithLabelValues(string(outcome)).Inc()
}

// RecordTerminalFailures adds the number of messages that can no longer be retried.
// RecordTerminalFailures 按无法继续重试的邮件任务数量增加计数。
func (m *Metrics) RecordTerminalFailures(count uint64) {
	if m != nil && count > 0 {
		m.terminalFailure.Add(float64(count))
	}
}

// RecordOutboxStats publishes a database snapshot without including message or recipient identifiers.
// RecordOutboxStats 发布数据库快照，不包含邮件或收件人标识。
func (m *Metrics) RecordOutboxStats(stats application.OutboxStats, refreshedAt time.Time) {
	if m == nil {
		return
	}
	m.outboxMessages.WithLabelValues("pending").Set(float64(stats.Pending))
	m.outboxMessages.WithLabelValues("sending").Set(float64(stats.Sending))
	m.outboxMessages.WithLabelValues("failed").Set(float64(stats.Failed))
	oldestAge := stats.OldestPendingAge.Seconds()
	if oldestAge < 0 {
		oldestAge = 0
	}
	m.oldestPending.Set(oldestAge)
	m.lastRefresh.Set(float64(refreshedAt.Unix()))
}

// RecordOutboxStatsFailure increments the snapshot failure counter.
// RecordOutboxStatsFailure 增加发件箱快照刷新失败计数。
func (m *Metrics) RecordOutboxStatsFailure() {
	if m != nil {
		m.refreshFailure.Inc()
	}
}
