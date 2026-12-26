package application

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"text/template"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

type outboxStub struct {
	mu          sync.Mutex
	queued      []OutboxMessage
	completed   chan string
	retries     chan time.Duration
	completeErr error
	retryErr    error
	stats       OutboxStats
	statsErr    error
	swept       int64
	sweepErr    error
	claimCalls  int
	claimSignal chan struct{}
}

func (s *outboxStub) Claim(ctx context.Context) (*OutboxMessage, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.claimCalls++
	if s.claimSignal != nil {
		select {
		case s.claimSignal <- struct{}{}:
		default:
		}
	}
	if len(s.queued) == 0 {
		return nil, nil
	}
	message := s.queued[0]
	s.queued = s.queued[1:]
	message.Attempts++
	if message.LeaseRemaining <= 0 {
		message.LeaseRemaining = time.Minute
	}
	if message.ExpiresIn <= 0 {
		message.ExpiresIn = time.Hour
	}
	return &message, nil
}

func (s *outboxStub) Complete(_ context.Context, id string, _ int) error {
	if s.completed != nil {
		s.completed <- id
	}
	return s.completeErr
}

func (s *outboxStub) Retry(_ context.Context, _ string, _ int, delay time.Duration) (RetryResult, error) {
	if s.retries != nil {
		s.retries <- delay
	}
	return RetryScheduled, s.retryErr
}

func (s *outboxStub) Sweep(ctx context.Context, _ int) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	return s.swept, s.sweepErr
}

func (s *outboxStub) claimCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.claimCalls
}

func (s *outboxStub) Stats(ctx context.Context) (OutboxStats, error) {
	if err := ctx.Err(); err != nil {
		return OutboxStats{}, err
	}
	return s.stats, s.statsErr
}

type transportStub func(context.Context, string, string, string) error

func TestPrepareRejectsNilServiceBeforeInspectingObserver(t *testing.T) {
	var service *Service
	if result, err := service.Prepare(context.Background(), EmailCommand{}); !errors.Is(err, ErrInvalidCommand) || result.ID != "" {
		t.Fatal("invalid receiver accepted", err)
	}
}

func (f transportStub) Send(ctx context.Context, to, subject, body string) error {
	return f(ctx, to, subject, body)
}

func newTestService(outbox OutboxStore, transport EmailTransport, key []byte) (*Service, error) {
	return NewService(outbox, transport, key, WorkerConfig{WorkerCount: 4, PollInterval: time.Second, SendTimeout: 10 * time.Second}, nil)
}

type observerStub struct{ terminalFailures uint64 }

func (o *observerStub) RecordDelivery(context.Context, DeliveryOutcome) {}
func (o *observerStub) RecordTerminalFailures(ctx context.Context, count uint64) {
	o.terminalFailures += count
}
func (o *observerStub) RecordOutboxStats(context.Context, OutboxStats, time.Time) {}
func (o *observerStub) RecordOutboxStatsFailure(context.Context)                  {}

func TestPrepareUsesAllowListedTemplateAndEncryptsBody(t *testing.T) {
	key := make([]byte, 32)
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), key)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	link := "https://app.example.com/verify-email?token=secret-token"
	prepared, err := service.Prepare(context.Background(), EmailCommand{Template: TemplateEmailVerification, Recipient: "user@example.com", Variables: map[string]string{"action_url": link}, AvailableAt: now, ExpiresAt: now.Add(24 * time.Hour)})
	if err != nil {
		t.Fatalf("prepare verification email: %v", err)
	}
	if prepared.Subject != "Verify your email address" || prepared.Ciphertext == "" || strings.Contains(prepared.Ciphertext, "secret-token") {
		t.Fatalf("prepared email contains unexpected data: %+v", prepared)
	}
	body, err := cryptoutil.NewCrypto(key).Open(prepared.Ciphertext)
	if err != nil {
		t.Fatalf("decrypt prepared email: %v", err)
	}
	if !strings.Contains(body, link) || !strings.Contains(body, "24 hours") {
		t.Fatalf("rendered verification body = %q", body)
	}
}

func TestPrepareRendersExpiryTextFromCommandDuration(t *testing.T) {
	key := make([]byte, 32)
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), key)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		template TemplateID
		ttl      time.Duration
		text     string
	}{
		{name: "verification 24 hours", template: TemplateEmailVerification, ttl: 24 * time.Hour, text: "24 hours"},
		{name: "verification 48 hours", template: TemplateEmailVerification, ttl: 48 * time.Hour, text: "48 hours"},
		{name: "password reset 30 minutes", template: TemplatePasswordReset, ttl: 30 * time.Minute, text: "30 minutes"},
		{name: "singular hour", template: TemplateEmailVerification, ttl: time.Hour, text: "1 hour"},
		{name: "singular minute", template: TemplatePasswordReset, ttl: time.Minute, text: "1 minute"},
		{name: "combined units", template: TemplateEmailVerification, ttl: 90 * time.Minute, text: "1 hour and 30 minutes"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			now := time.Now().UTC()
			command := EmailCommand{
				Template:    test.template,
				Recipient:   "user@example.com",
				Variables:   map[string]string{"action_url": "https://app.example.com/action?token=secret"},
				AvailableAt: now,
				ExpiresAt:   now.Add(test.ttl),
			}
			prepared, err := service.Prepare(context.Background(), command)
			if err != nil {
				t.Fatalf("prepare email: %v", err)
			}
			body, err := cryptoutil.NewCrypto(key).Open(prepared.Ciphertext)
			if err != nil {
				t.Fatalf("decrypt prepared email: %v", err)
			}
			want := "This link expires in " + test.text + "."
			if !strings.Contains(body, want) {
				t.Fatalf("rendered body = %q, want expiry text %q", body, want)
			}
		})
	}
}

func TestPrepareRejectsExpiryThatCannotBeDisplayedExactly(t *testing.T) {
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	_, err = service.Prepare(context.Background(), EmailCommand{
		Template:    TemplatePasswordReset,
		Recipient:   "user@example.com",
		Variables:   map[string]string{"action_url": "https://app.example.com/reset?token=secret"},
		AvailableAt: now,
		ExpiresAt:   now.Add(30*time.Minute + 30*time.Second),
	})
	if !errors.Is(err, ErrUnsupportedExpiry) {
		t.Fatalf("Prepare() error = %v, want %v", err, ErrUnsupportedExpiry)
	}
}

func TestPrepareReportsInvalidRenderedBodySeparatelyFromCommandErrors(t *testing.T) {
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	command := EmailCommand{
		Template: "security-alert", Recipient: "user@example.com",
		Variables:   map[string]string{"action_url": "https://app.example.com/account?event=login"},
		AvailableAt: now, ExpiresAt: now.Add(time.Hour),
	}
	definition := service.templates[command.Template]
	definition.body = template.Must(template.New("empty").Parse(""))
	service.templates[command.Template] = definition
	if _, err := service.Prepare(context.Background(), command); !errors.Is(err, ErrInvalidRenderedBody) {
		t.Fatalf("empty rendered body error = %v, want %v", err, ErrInvalidRenderedBody)
	}
	definition.body = template.Must(template.New("oversized").Parse(strings.Repeat("x", maxEmailBodyBytes+1)))
	service.templates[command.Template] = definition
	if _, err := service.Prepare(context.Background(), command); !errors.Is(err, ErrInvalidRenderedBody) {
		t.Fatalf("oversized rendered body error = %v, want %v", err, ErrInvalidRenderedBody)
	}
}

func TestNewServiceRejectsUnboundedWorkerSettings(t *testing.T) {
	base := WorkerConfig{WorkerCount: 4, PollInterval: time.Second, SendTimeout: 10 * time.Second}
	tests := []struct {
		name   string
		update func(*WorkerConfig)
	}{
		{name: "zero workers", update: func(c *WorkerConfig) { c.WorkerCount = 0 }},
		{name: "too many workers", update: func(c *WorkerConfig) { c.WorkerCount = 33 }},
		{name: "poll interval too short", update: func(c *WorkerConfig) { c.PollInterval = time.Millisecond }},
		{name: "poll interval too long", update: func(c *WorkerConfig) { c.PollInterval = 31 * time.Second }},
		{name: "send timeout too short", update: func(c *WorkerConfig) { c.SendTimeout = time.Millisecond }},
		{name: "send timeout too long", update: func(c *WorkerConfig) { c.SendTimeout = 2 * time.Minute }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			settings := base
			test.update(&settings)
			if _, err := NewService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32), settings, nil); err == nil {
				t.Fatal("invalid worker settings were accepted")
			}
		})
	}
}

func TestNewServiceAcceptsWorkerSettingBoundaries(t *testing.T) {
	for _, settings := range []WorkerConfig{
		{WorkerCount: 1, PollInterval: 100 * time.Millisecond, SendTimeout: time.Second},
		{WorkerCount: 32, PollInterval: 30 * time.Second, SendTimeout: time.Minute},
	} {
		if _, err := NewService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32), settings, nil); err != nil {
			t.Errorf("valid worker settings %+v rejected: %v", settings, err)
		}
	}
}

func TestDeliveryBudgetUsesDatabaseReportedRemainingDurations(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("message body")
	if err != nil {
		t.Fatal(err)
	}
	remaining := make(chan time.Duration, 1)
	transport := transportStub(func(ctx context.Context, _, _, _ string) error {
		deadline, ok := ctx.Deadline()
		if !ok {
			return errors.New("delivery context has no bounded deadline")
		}
		remaining <- time.Until(deadline)
		return nil
	})
	service, err := NewService(&outboxStub{}, transport, key, WorkerConfig{
		WorkerCount: 1, PollInterval: time.Second, SendTimeout: 10 * time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	service.deliver(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)), OutboxMessage{
		ID: "budget-id", Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext,
		LeaseRemaining: 2 * time.Second, ExpiresIn: time.Hour, Attempts: 1,
	})
	select {
	case duration := <-remaining:
		if duration <= time.Second || duration > 2*time.Second {
			t.Fatalf("send deadline remaining = %s, want the database lease budget near 2s", duration)
		}
	default:
		t.Fatal("SMTP transport did not receive a database-derived delivery budget")
	}
}

func TestLeaseLostIsLoggedAtDebugWithSafeSentinel(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("message body")
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxStub{completeErr: domain.ErrLeaseLost, retryErr: domain.ErrLeaseLost}
	service, err := newTestService(outbox, transportStub(func(context.Context, string, string, string) error { return nil }), key)
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	log := slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	service.deliver(context.Background(), log, OutboxMessage{
		ID: "message-id", Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext,
		LeaseRemaining: time.Minute, ExpiresIn: time.Hour, Attempts: 1,
	})
	service.retry(context.Background(), log, OutboxMessage{ID: "retry-id", Attempts: 1}, context.DeadlineExceeded)
	output := logs.String()
	if strings.Count(output, "level=DEBUG") != 2 || !strings.Contains(output, "error_sentinel=\"notification outbox lease lost\"") {
		t.Fatalf("lease loss logs = %q, want two debug records with safe sentinel name", output)
	}
	if strings.Contains(output, "level=ERROR") {
		t.Fatalf("expected lease loss not to be logged as an error: %q", output)
	}
}

func TestDeliveryLogsErrorTypeWithoutSensitiveErrorText(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("message body")
	if err != nil {
		t.Fatal(err)
	}
	secretError := errors.New("smtp rejected user@example.com with token=private-value")
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error {
		return secretError
	}), key)
	if err != nil {
		t.Fatal(err)
	}
	var logs strings.Builder
	service.deliver(context.Background(), slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})), OutboxMessage{
		ID: "message-id", Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext,
		LeaseRemaining: time.Minute, ExpiresIn: time.Hour, Attempts: 1,
	})
	output := logs.String()
	if strings.Contains(output, secretError.Error()) || strings.Contains(output, "user@example.com") || strings.Contains(output, "private-value") {
		t.Fatalf("delivery logs contain sensitive error details: %q", output)
	}
	if !strings.Contains(output, "error_type=") || !strings.Contains(output, "message_id=message-id") {
		t.Fatalf("delivery logs do not include safe diagnostic fields: %q", output)
	}
}

func TestRunBoundsConcurrentDeliveriesByWorkerCount(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("message body")
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxStub{queued: make([]OutboxMessage, 5)}
	for i := range outbox.queued {
		outbox.queued[i] = OutboxMessage{
			ID: fmt.Sprintf("message-%d", i), Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext,
			LeaseRemaining: time.Minute, ExpiresIn: time.Hour,
		}
	}
	started := make(chan struct{}, len(outbox.queued))
	var active atomic.Int32
	var maximum atomic.Int32
	transport := transportStub(func(ctx context.Context, _, _, _ string) error {
		current := active.Add(1)
		for observed := maximum.Load(); current > observed && !maximum.CompareAndSwap(observed, current); observed = maximum.Load() {
		}
		started <- struct{}{}
		<-ctx.Done()
		active.Add(-1)
		return ctx.Err()
	})
	service, err := NewService(outbox, transport, key, WorkerConfig{
		WorkerCount: 2, PollInterval: 100 * time.Millisecond, SendTimeout: time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); close(done) }()
	for range 2 {
		select {
		case <-started:
		case <-time.After(time.Second):
			cancel()
			<-done
			t.Fatal("worker pool did not start two concurrent deliveries")
		}
	}
	select {
	case <-started:
		cancel()
		<-done
		t.Fatal("worker pool exceeded its configured concurrency")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker pool did not stop after cancellation")
	}
	if got := maximum.Load(); got != 2 {
		t.Fatalf("maximum concurrent deliveries = %d, want 2", got)
	}
}

func TestRunHonorsConfiguredPollInterval(t *testing.T) {
	outbox := &outboxStub{claimSignal: make(chan struct{}, 4)}
	service, err := NewService(outbox, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32), WorkerConfig{
		WorkerCount: 1, PollInterval: 250 * time.Millisecond, SendTimeout: time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx, slog.New(slog.NewTextHandler(io.Discard, nil))); close(done) }()
	select {
	case <-outbox.claimSignal:
	case <-time.After(time.Second):
		cancel()
		<-done
		t.Fatal("worker did not perform its initial outbox claim")
	}
	time.Sleep(40 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
	if got := outbox.claimCount(); got != 1 {
		t.Fatalf("claims during less than one configured poll interval = %d, want 1", got)
	}
}

func TestSweepRecordsAllTerminalFailures(t *testing.T) {
	outbox := &outboxStub{swept: 7}
	observer := &observerStub{}
	service, err := NewService(outbox, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32), WorkerConfig{
		WorkerCount: 1, PollInterval: time.Second, SendTimeout: time.Second,
	}, observer)
	if err != nil {
		t.Fatal(err)
	}
	service.sweepOnce(context.Background(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	if observer.terminalFailures != 7 {
		t.Fatalf("terminal failure metric increments = %d, want 7", observer.terminalFailures)
	}
}

func TestPrepareSecurityAlertIncludesLinkWithoutExpiry(t *testing.T) {
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	prepared, err := service.Prepare(context.Background(), EmailCommand{
		Template:    "security-alert",
		Recipient:   "user@example.com",
		Variables:   map[string]string{"action_url": "https://app.example.com/account?event=login"},
		AvailableAt: now,
		ExpiresAt:   now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("prepare security alert: %v", err)
	}
	body, err := cryptoutil.NewCrypto(make([]byte, 32)).Open(prepared.Ciphertext)
	if err != nil {
		t.Fatalf("decrypt security alert: %v", err)
	}
	if strings.Contains(body, "expires in") || !strings.Contains(body, "https://app.example.com/account?event=login") {
		t.Fatalf("unexpected security alert body: %q", body)
	}
}

func TestPrepareRejectsUnknownTemplateAndUnsafeCommand(t *testing.T) {
	service, err := newTestService(&outboxStub{}, transportStub(func(context.Context, string, string, string) error { return nil }), make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	base := EmailCommand{Template: TemplateEmailVerification, Recipient: "user@example.com", Variables: map[string]string{"action_url": "https://app.example.com/verify-email?token=x"}, AvailableAt: now, ExpiresAt: now.Add(time.Hour)}
	tests := []struct {
		name    string
		command EmailCommand
		want    error
	}{
		{name: "retired invitation", command: func() EmailCommand { c := base; c.Template = "organization-invitation"; return c }(), want: ErrUnknownTemplate},
		{name: "unknown template", command: EmailCommand{Template: "custom", Recipient: base.Recipient, Variables: base.Variables, AvailableAt: now, ExpiresAt: now.Add(time.Hour)}, want: ErrUnknownTemplate},
		{name: "header injection in recipient", command: func() EmailCommand { c := base; c.Recipient = "user@example.com\r\nBcc: victim@example.com"; return c }(), want: ErrInvalidCommand},
		{name: "missing template variable", command: func() EmailCommand { c := base; c.Variables = nil; return c }(), want: ErrInvalidCommand},
		{name: "caller cannot supply ttl", command: func() EmailCommand {
			c := base
			c.Variables = map[string]string{"action_url": base.Variables["action_url"], "ttl": "48 hours"}
			return c
		}(), want: ErrInvalidCommand},
		{name: "caller cannot supply arbitrary variable", command: func() EmailCommand {
			c := base
			c.Variables = map[string]string{"action_url": base.Variables["action_url"], "unexpected": "value"}
			return c
		}(), want: ErrInvalidCommand},
		{name: "unsafe action URL", command: func() EmailCommand {
			c := base
			c.Variables = map[string]string{"action_url": "http://attacker.example.com/token"}
			return c
		}(), want: ErrInvalidCommand},
		{name: "expired email", command: func() EmailCommand { c := base; c.ExpiresAt = now.Add(-time.Second); return c }(), want: ErrInvalidCommand},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := service.Prepare(context.Background(), test.command); !errors.Is(err, test.want) {
				t.Fatalf("Prepare error = %v, want %v", err, test.want)
			}
		})
	}
}

type concurrentTransport struct {
	mu      sync.Mutex
	active  int
	maximum int
	started chan struct{}
	release chan struct{}
}

func (s *concurrentTransport) Send(ctx context.Context, _, _, _ string) error {
	s.mu.Lock()
	s.active++
	if s.active > s.maximum {
		s.maximum = s.active
	}
	s.mu.Unlock()
	s.started <- struct{}{}
	select {
	case <-ctx.Done():
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
		return ctx.Err()
	case <-s.release:
		s.mu.Lock()
		s.active--
		s.mu.Unlock()
		return nil
	}
}

func TestRunBoundsConcurrentDeliveriesAndWaitsOnShutdown(t *testing.T) {
	workerCount := 4
	key := make([]byte, 32)
	cipher := cryptoutil.NewCrypto(key)
	queued := make([]OutboxMessage, 5)
	for i := range queued {
		body, err := cipher.Seal("body")
		if err != nil {
			t.Fatal(err)
		}
		queued[i] = OutboxMessage{ID: string(rune('a' + i)), Recipient: "user@example.com", Subject: "subject", Ciphertext: body, ExpiresIn: time.Hour, LeaseRemaining: time.Minute}
	}
	outbox := &outboxStub{queued: queued, completed: make(chan string, len(queued))}
	transport := &concurrentTransport{started: make(chan struct{}, len(queued)), release: make(chan struct{})}
	service, err := newTestService(outbox, transport, key)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx, nil); close(done) }()
	for range workerCount {
		select {
		case <-transport.started:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("worker pool did not start the bounded set of deliveries")
		}
	}
	select {
	case <-transport.started:
		cancel()
		t.Fatal("worker pool exceeded its concurrency limit")
	case <-time.After(30 * time.Millisecond):
	}
	close(transport.release)
	for range len(queued) {
		select {
		case <-outbox.completed:
		case <-time.After(time.Second):
			cancel()
			t.Fatal("worker pool did not complete queued deliveries")
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
	transport.mu.Lock()
	maximum := transport.maximum
	transport.mu.Unlock()
	if maximum != workerCount {
		t.Fatalf("maximum concurrent deliveries = %d, want %d", maximum, workerCount)
	}
}

func TestRunDoesNotRetryAfterSMTPAcceptedButAcknowledgementFailed(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("body")
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxStub{
		queued:      []OutboxMessage{{ID: "accepted-id", Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext}},
		completed:   make(chan string, 1),
		retries:     make(chan time.Duration, 1),
		completeErr: errors.New("database acknowledgement failure"),
	}
	service, err := newTestService(outbox, transportStub(func(context.Context, string, string, string) error { return nil }), key)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx, nil); close(done) }()
	select {
	case <-outbox.completed:
	case <-time.After(time.Second):
		cancel()
		t.Fatal("successful SMTP DATA response was not acknowledged")
	}
	select {
	case <-outbox.retries:
		cancel()
		t.Fatal("accepted email was scheduled for immediate retry after acknowledgement failure")
	case <-time.After(50 * time.Millisecond):
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

func TestRunRetriesDeliveryFailureWithBackoff(t *testing.T) {
	key := make([]byte, 32)
	ciphertext, err := cryptoutil.NewCrypto(key).Seal("body")
	if err != nil {
		t.Fatal(err)
	}
	outbox := &outboxStub{queued: []OutboxMessage{{ID: "email-id", Recipient: "user@example.com", Subject: "subject", Ciphertext: ciphertext}}, retries: make(chan time.Duration, 1)}
	service, err := newTestService(outbox, transportStub(func(context.Context, string, string, string) error { return errors.New("smtp failure") }), key)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { service.Run(ctx, nil); close(done) }()
	select {
	case delay := <-outbox.retries:
		if delay != 30*time.Second {
			cancel()
			t.Fatalf("retry delay = %s, want first 30-second backoff", delay)
		}
	case <-time.After(time.Second):
		cancel()
		t.Fatal("failed delivery was not scheduled for retry")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
}

type deliveryContextKey struct{}
type contextObserver struct {
	observerStub
	endErr error
}

func (o *contextObserver) StartDelivery(ctx context.Context, _ OutboxMessage) (context.Context, func(error)) {
	return context.WithValue(ctx, deliveryContextKey{}, "attempt-context"), func(err error) { o.endErr = err }
}

type cleanupOutbox struct {
	outboxStub
	associated, bounded, live bool
}

func (s *cleanupOutbox) Retry(ctx context.Context, _ string, _ int, _ time.Duration) (RetryResult, error) {
	s.associated = ctx.Value(deliveryContextKey{}) == "attempt-context"
	_, s.bounded = ctx.Deadline()
	s.live = ctx.Err() == nil
	return RetryScheduled, nil
}

// TestCanceledDeliveryPreservesAttemptContextForBoundedRetry prevents shutdown from losing association or skipping retry updates.
// TestCanceledDeliveryPreservesAttemptContextForBoundedRetry 防止停机丢失关联或跳过重试更新。
func TestCanceledDeliveryPreservesAttemptContextForBoundedRetry(t *testing.T) {
	outbox := &cleanupOutbox{}
	observer := &contextObserver{}
	service, err := NewService(outbox, transportStub(func(context.Context, string, string, string) error {
		t.Fatal("canceled attempt must not send")
		return nil
	}), make([]byte, 32), WorkerConfig{WorkerCount: 1, PollInterval: time.Second, SendTimeout: time.Second}, observer)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	service.deliver(ctx, slog.New(slog.NewJSONHandler(io.Discard, nil)), OutboxMessage{ID: "task", Attempts: 1})
	if !outbox.associated || !outbox.bounded || !outbox.live || !errors.Is(observer.endErr, context.Canceled) {
		t.Fatalf("retry lost context/deadline or attempt outcome: %+v %v", outbox, observer.endErr)
	}
}
