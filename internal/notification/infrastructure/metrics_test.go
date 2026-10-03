package infrastructure

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
)

func TestMetricsExposeOnlyLowCardinalityNotificationData(t *testing.T) {
	metrics, err := NewMetrics()
	if err != nil {
		t.Fatalf("create notification metrics: %v", err)
	}
	metrics.RecordOutboxStats(application.OutboxStats{
		Pending: 3, Sending: 2, Failed: 1, OldestPendingAge: 6 * time.Minute,
	}, time.Unix(1_800_000_000, 0))
	metrics.RecordDelivery(application.DeliveryFailed)
	metrics.RecordTerminalFailures(1)
	metrics.RecordOutboxStatsFailure()

	response := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	if response.Code != 200 {
		t.Fatalf("metrics status = %d, want 200", response.Code)
	}
	body := response.Body.String()
	for _, expected := range []string{
		`knowledge_core_notification_outbox_messages{state="pending"} 3`,
		`knowledge_core_notification_outbox_messages{state="sending"} 2`,
		`knowledge_core_notification_outbox_messages{state="failed"} 1`,
		`knowledge_core_notification_outbox_oldest_pending_age_seconds 360`,
		`knowledge_core_notification_delivery_attempts_total{outcome="failure"} 1`,
		`knowledge_core_notification_terminal_failures_total 1`,
		`knowledge_core_notification_outbox_stats_refresh_failures_total 1`,
		`knowledge_core_notification_outbox_stats_last_success_timestamp_seconds 1.8e+09`,
	} {
		if !strings.Contains(body, expected) {
			t.Errorf("metrics output missing %q:\n%s", expected, body)
		}
	}
	for _, forbidden := range []string{"user@example.com", "recipient", "ciphertext", "token", "message_id"} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Errorf("metrics output contains forbidden identifier %q", forbidden)
		}
	}
}
