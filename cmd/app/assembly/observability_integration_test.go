package assembly_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	identity "github.com/HappyLadySauceM/Knowledge-Core/internal/identity/application"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/application"
	ninfra "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/observability"
	"go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	traceapi "go.opentelemetry.io/otel/trace"
)

// TestDurableCorrelationAndRollback applies the complete migration chain and reconstructs attempts from PostgreSQL.
// TestDurableCorrelationAndRollback 应用完整迁移链，并从 PostgreSQL 恢复投递尝试。
func TestDurableCorrelationAndRollback(t *testing.T) {
	f := newFixture(t)
	runtime, err := observability.New(f.ctx, observability.Config{}, "test")
	if err != nil {
		t.Fatal(err)
	}
	_ = runtime.Traces.Shutdown(context.Background())
	recorder := tracetest.NewSpanRecorder()
	runtime.Traces = trace.NewTracerProvider(trace.WithSpanProcessor(recorder))
	defer runtime.Shutdown(context.Background())
	if err := runtime.InstrumentDatabase(f.db); err != nil {
		t.Fatal(err)
	}
	service, err := identity.New(identity.Dependencies{Tracer: runtime.Scope("identity"), Accounts: f.ids, Sessions: f.ids, Tokens: f.ids, Flows: f.ids, Work: assembly.NewIdentityWork(f.db, runtime), Passwords: passwordStub{}, EmailPreparer: f.mail}, "https://example.com", 30*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ctx := observability.WithRequestID(f.ctx, "durable-request")
	ctx, end := runtime.Scope("request").Start(ctx, "test")
	sourceID, rootSpanID := observability.IDs(ctx)
	query := f.db.WithContext(ctx)
	var databaseTime time.Time
	for range 2 {
		if err := query.Raw("SELECT clock_timestamp()").Scan(&databaseTime).Error; err != nil {
			t.Fatal(err)
		}
		if _, id := observability.IDs(query.Statement.Context); id != rootSpanID {
			t.Fatal("database callback leaked its context into subsequent operations")
		}
	}
	if err := service.Register(ctx, "secret-email@example.com"); err != nil {
		t.Fatal(err)
	}
	message, err := ninfra.NewStore(f.db).Claim(f.ctx)
	if err != nil || message == nil {
		t.Fatalf("claim: %v %v", message, err)
	}
	if !strings.Contains(message.Traceparent, sourceID) || message.RequestID != "durable-request" {
		t.Fatal("source not persisted")
	}
	var producer trace.ReadOnlySpan
	for _, s := range recorder.Ended() {
		if s.Name() == "notification.enqueue" {
			producer = s
		}
	}
	if producer == nil || !strings.Contains(message.Traceparent, producer.SpanContext().SpanID().String()) {
		t.Fatal("saved context does not belong to producer span")
	}
	observer := assembly.NotificationObserver{Runtime: runtime}
	attempt, finish := observer.StartDelivery(f.ctx, *message)
	firstID, _ := observability.IDs(attempt)
	if firstID == sourceID || observability.SourceTraceID(attempt) != sourceID {
		t.Fatal("attempt is not an independent linked trace")
	}
	finish(errors.New("secret SMTP rejection"))
	if _, err := ninfra.NewStore(f.db).Retry(f.ctx, message.ID, message.Attempts, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	// Reconstruct from a fresh adapter, without retaining the original enqueue context.
	// 使用全新适配器恢复，不保留原入队上下文。
	time.Sleep(5 * time.Millisecond)
	next, err := ninfra.NewStore(f.db).Claim(f.ctx)
	if err != nil || next == nil || next.Attempts != 2 {
		t.Fatalf("retry not restored: %v %v", next, err)
	}
	attempt, finish = observer.StartDelivery(f.ctx, *next)
	secondID, _ := observability.IDs(attempt)
	if secondID == sourceID || secondID == firstID || observability.SourceTraceID(attempt) != sourceID {
		t.Fatal("retry linkage changed")
	}
	finish(nil)
	if err := ninfra.NewStore(f.db).Complete(f.ctx, next.ID, next.Attempts); err != nil {
		t.Fatal(err)
	}

	account := f.account(t, "owner@example.com")
	org, err := organization.New(organization.Dependencies{Tracer: runtime.Scope("organization"), Work: assembly.NewOrganizationWork(f.db, runtime), Queries: f.orgs, Invitations: f.orgs, Directory: f.ids, EmailPreparer: f.mail}, "https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	created, err := org.Create(ctx, organization.CreateCommand{UserID: string(account.Snapshot().ID), Name: "Example"})
	if err != nil {
		t.Fatal(err)
	}
	var audit struct{ TraceID, SpanID, RequestID string }
	if err := f.db.Raw("SELECT trace_id, span_id, request_id FROM audit_events WHERE organization_id=?", created.ID).Scan(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if audit.TraceID != sourceID || len(audit.SpanID) != 16 || audit.RequestID != "durable-request" {
		t.Fatalf("audit correlation missing: %+v", audit)
	}
	prepared, err := f.mail.Prepare(ctx, notification.EmailCommand{Recipient: "rollback@example.com", AvailableAt: time.Now(), ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	injected := errors.New("rollback after enqueue")
	err = assembly.NewIdentityWork(f.db, runtime).Within(ctx, func(tx identity.Transaction) error {
		if err := tx.Emails.Enqueue(ctx, prepared); err != nil {
			return err
		}
		return injected
	})
	if !errors.Is(err, injected) {
		t.Fatal(err)
	}
	var count int64
	if err := f.db.Table("email_outbox").Where("id=?", prepared.ID).Count(&count).Error; err != nil || count != 0 {
		t.Fatal("correlated outbox append escaped rollback", err)
	}
	// Legacy rows have empty metadata and must remain deliverable without links.
	// 旧任务的元数据为空，仍须能够正常投递且没有来源 Link。
	if err := ninfra.NewStore(f.db).Enqueue(f.ctx, prepared); err != nil {
		t.Fatal(err)
	}
	legacy, err := ninfra.NewStore(f.db).Claim(f.ctx)
	if err != nil || legacy == nil || legacy.Traceparent != "" {
		t.Fatalf("legacy task invalid: %v %v", legacy, err)
	}
	legacyCtx, legacyEnd := observer.StartDelivery(f.ctx, *legacy)
	if observability.SourceTraceID(legacyCtx) != "" {
		t.Fatal("legacy task acquired an invented source")
	}
	legacyEnd(nil)
	if err := ninfra.NewStore(f.db).Complete(f.ctx, legacy.ID, legacy.Attempts); err != nil {
		t.Fatal(err)
	}
	end(nil)
	databaseSpans := 0
	attempts := 0
	for _, span := range recorder.Ended() {
		if strings.HasPrefix(span.Name(), "postgres.") {
			databaseSpans++
			if span.SpanKind() != traceapi.SpanKindClient {
				t.Fatal("database span not client")
			}
		}
		if span.Name() == "notification.delivery" {
			if len(span.Links()) == 0 {
				continue
			}
			attempts++
			if len(span.Links()) != 1 || span.Links()[0].SpanContext.SpanID() != producer.SpanContext().SpanID() {
				t.Fatal("attempt link missing")
			}
		}
		for _, attr := range span.Attributes() {
			if strings.Contains(attr.Value.AsString(), "secret") {
				t.Fatal("database or dependency parameters leaked")
			}
		}
	}
	if databaseSpans < 10 || attempts != 2 {
		t.Fatalf("missing database/attempt spans: %d %d", databaseSpans, attempts)
	}
}
