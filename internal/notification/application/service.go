// Package application coordinates notification composition and delivery.
// Package application 编排通知内容生成与投递。
package application

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"sync"
	"text/template"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/notification/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
)

const (
	operationTimeout  = 5 * time.Second
	maxEmailBodyBytes = 64 << 10
	sweepInterval     = 30 * time.Second
)

var (
	// ErrInvalidConfiguration indicates missing dependencies or invalid worker limits.
	// ErrInvalidConfiguration 表示依赖缺失或 worker 限制无效。
	ErrInvalidConfiguration = errors.New("invalid notification configuration")
	// ErrUnavailable indicates a notification storage dependency failure.
	// ErrUnavailable 表示通知存储依赖失败。
	ErrUnavailable = errors.New("notification dependency unavailable")
	// ErrLeaseLost identifies a stale delivery attempt.
	// ErrLeaseLost 标识已失效的投递尝试。
	ErrLeaseLost = domain.ErrLeaseLost
	// ErrInvalidCommand indicates malformed recipient, timing, or template data.
	// ErrInvalidCommand 表示收件人、时间或模板数据无效。
	ErrInvalidCommand = domain.ErrInvalidEmailCommand
	// ErrUnknownTemplate indicates a template identifier outside the fixed allow-list.
	// ErrUnknownTemplate 表示模板标识不在固定白名单中。
	ErrUnknownTemplate = errors.New("unknown email template")
	// ErrUnsupportedExpiry indicates an expiry interval that cannot be stated exactly in the template.
	// ErrUnsupportedExpiry 表示邮件模板无法准确表达该有效期限。
	ErrUnsupportedExpiry = errors.New("unsupported email expiry interval")
	// ErrInvalidRenderedBody indicates an empty or oversized rendered template result.
	// ErrInvalidRenderedBody 表示模板渲染结果为空或超过允许大小。
	ErrInvalidRenderedBody = errors.New("invalid rendered email body")
)

type templateDefinition struct {
	subject   string
	body      *template.Template
	injectTTL bool
}

type Service struct {
	outbox       OutboxStore
	transport    EmailTransport
	crypto       *cryptoutil.Crypto
	templates    map[TemplateID]templateDefinition
	workerCount  int
	pollInterval time.Duration
	sendTimeout  time.Duration
	observer     WorkerObserver
}

// NewService validates dependencies and compiles the bundled templates for later delivery.
// NewService 校验依赖并编译内置模板，供后续投递使用。
func NewService(outbox OutboxStore, transport EmailTransport, encryptionKey []byte, workerConfig WorkerConfig, observer WorkerObserver) (*Service, error) {
	if outbox == nil || transport == nil || len(encryptionKey) != 32 || workerConfig.WorkerCount < 1 || workerConfig.WorkerCount > 32 || workerConfig.PollInterval < 100*time.Millisecond || workerConfig.PollInterval > 30*time.Second || workerConfig.SendTimeout < time.Second || workerConfig.SendTimeout > time.Minute {
		return nil, ErrInvalidConfiguration
	}
	templates, err := loadTemplates()
	if err != nil {
		return nil, fmt.Errorf("load notification templates: %w", err)
	}
	return &Service{
		outbox: outbox, transport: transport, crypto: cryptoutil.NewCrypto(encryptionKey), templates: templates,
		workerCount: workerConfig.WorkerCount, pollInterval: workerConfig.PollInterval, sendTimeout: workerConfig.SendTimeout, observer: observer,
	}, nil
}

// Prepare renders an allow-listed template and encrypts its body before the caller's database transaction.
// Prepare 在调用方开启数据库事务前渲染白名单模板并加密正文。
func (s *Service) Prepare(ctx context.Context, command EmailCommand) (result PreparedEmail, retErr error) {
	if s == nil || s.crypto == nil || ctx == nil {
		return PreparedEmail{}, ErrInvalidCommand
	}
	if observer, ok := s.observer.(interface {
		Start(context.Context, string) (context.Context, func(error))
	}); ok {
		var end func(error)
		ctx, end = observer.Start(ctx, "Prepare")
		defer func() { end(retErr) }()
	}
	if err := ctx.Err(); err != nil {
		return PreparedEmail{}, err
	}
	definition, ok := s.templates[command.Template]
	if !ok {
		return PreparedEmail{}, ErrUnknownTemplate
	}
	if err := (domain.EmailCommand{Template: domain.TemplateID(command.Template), Recipient: command.Recipient, Variables: command.Variables, AvailableAt: command.AvailableAt, ExpiresAt: command.ExpiresAt}).Validate(time.Now()); err != nil {
		return PreparedEmail{}, err
	}
	variables := command.Variables
	if definition.injectTTL {
		ttl, err := formatTTL(command.ExpiresAt.Sub(command.AvailableAt))
		if err != nil {
			return PreparedEmail{}, fmt.Errorf("format notification expiry: %w", err)
		}
		variables = make(map[string]string, len(command.Variables)+1)
		for key, value := range command.Variables {
			variables[key] = value
		}
		variables["ttl"] = ttl
	}
	var body bytes.Buffer
	if err := definition.body.Execute(&body, variables); err != nil {
		return PreparedEmail{}, fmt.Errorf("render notification template: %w", err)
	}
	if body.Len() == 0 || body.Len() > maxEmailBodyBytes {
		return PreparedEmail{}, ErrInvalidRenderedBody
	}
	ciphertext, err := s.crypto.Seal(body.String())
	if err != nil {
		return PreparedEmail{}, fmt.Errorf("encrypt notification body: %w", err)
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return PreparedEmail{}, err
	}
	return PreparedEmail{ID: id, Recipient: command.Recipient, Subject: definition.subject, Ciphertext: ciphertext, AvailableAt: command.AvailableAt.UTC(), ExpiresAt: command.ExpiresAt.UTC()}, nil
}

// Run polls the transactional outbox until cancellation and waits for all in-flight deliveries before returning.
// Run 持续轮询事务发件箱直到收到取消信号，并在返回前等待已启动的投递任务结束。
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	if s == nil || s.outbox == nil || s.transport == nil || ctx == nil {
		return
	}
	if log == nil {
		log = slog.Default()
	}
	slots := make(chan struct{}, s.workerCount)
	var workers sync.WaitGroup
	sweeperDone := make(chan struct{})
	go func() {
		defer close(sweeperDone)
		s.sweepLoop(ctx, log)
	}()
	defer func() {
		workers.Wait()
		<-sweeperDone
	}()
	for {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			workers.Wait()
			return
		}
		if gate, ok := s.transport.(interface{ Enabled(context.Context) bool }); ok && !gate.Enabled(ctx) {
			<-slots
			if !wait(ctx, s.pollInterval) {
				workers.Wait()
				return
			}
			continue
		}
		claimStarted := time.Now()
		message, err := s.outbox.Claim(ctx)
		if err != nil {
			<-slots
			if ctx.Err() != nil {
				workers.Wait()
				return
			}
			log.ErrorContext(ctx, "email outbox claim failed", "error_type", fmt.Sprintf("%T", err))
			if !wait(ctx, s.pollInterval) {
				workers.Wait()
				return
			}
			continue
		}
		if message == nil {
			<-slots
			if !wait(ctx, s.pollInterval) {
				workers.Wait()
				return
			}
			continue
		}
		elapsed := time.Since(claimStarted)
		message.LeaseRemaining -= elapsed
		message.ExpiresIn -= elapsed
		workers.Add(1)
		go func(message OutboxMessage) {
			defer workers.Done()
			defer func() { <-slots }()
			s.deliver(ctx, log, message)
		}(*message)
	}
}

func (s *Service) deliver(ctx context.Context, log *slog.Logger, message OutboxMessage) {
	log = log.With("attempt", message.Attempts)
	var deliveryErr error
	if observer, ok := s.observer.(DeliveryTracer); ok {
		var end func(error)
		ctx, end = observer.StartDelivery(ctx, message)
		defer func() { end(deliveryErr) }()
	}
	if err := ctx.Err(); err != nil {
		deliveryErr = err
		s.retry(ctx, log, message, err)
		return
	}
	sendTimeout := s.sendTimeout
	if message.LeaseRemaining < sendTimeout {
		sendTimeout = message.LeaseRemaining
	}
	if message.ExpiresIn < sendTimeout {
		sendTimeout = message.ExpiresIn
	}
	if sendTimeout <= 0 {
		deliveryErr = context.DeadlineExceeded
		s.recordDelivery(ctx, DeliveryFailed)
		s.retry(ctx, log, message, context.DeadlineExceeded)
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	body, err := s.crypto.Open(message.Ciphertext)
	if err == nil {
		err = s.transport.Send(sendCtx, message.Recipient, message.Subject, body)
	}
	cancel()
	if err != nil {
		deliveryErr = err
		s.recordDelivery(ctx, DeliveryFailed)
		s.retry(ctx, log, message, err)
		return
	}
	s.recordDelivery(ctx, DeliverySucceeded)
	stateCtx, stateCancel := context.WithTimeout(context.WithoutCancel(ctx), operationTimeout)
	err = s.outbox.Complete(stateCtx, message.ID, message.Attempts)
	stateCancel()
	if err != nil {
		deliveryErr = err
		if errors.Is(err, domain.ErrLeaseLost) {
			logOutboxError(log, ctx, slog.LevelDebug, "email outbox lease lost before completion", message.ID, err)
			return
		}
		logOutboxError(log, ctx, slog.LevelError, "email accepted but outbox acknowledgement failed", message.ID, err)
	}
}

func (s *Service) retry(ctx context.Context, log *slog.Logger, message OutboxMessage, cause error) {
	retryCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), operationTimeout)
	result, err := s.outbox.Retry(retryCtx, message.ID, message.Attempts, domain.RetryDelay(message.Attempts))
	cancel()
	if err != nil {
		if errors.Is(err, domain.ErrLeaseLost) {
			logOutboxError(log, ctx, slog.LevelDebug, "email outbox lease lost before retry", message.ID, err)
			return
		}
		logOutboxError(log, ctx, slog.LevelError, "email outbox retry update failed", message.ID, err)
		return
	}
	if result == RetryTerminal && s.observer != nil {
		s.observer.RecordTerminalFailures(ctx, 1)
	}
	logOutboxError(log, ctx, slog.LevelError, "email delivery failed", message.ID, cause)
}

func (s *Service) sweepLoop(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(sweepInterval)
	defer ticker.Stop()
	s.refreshOutboxStats(ctx, log)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.sweepOnce(ctx, log)
		}
	}
}

// sweepOnce expires bounded batches, counts terminal transitions, and refreshes operational metrics.
// sweepOnce 清理有界批次、统计终态转换，并刷新运行指标。
func (s *Service) sweepOnce(ctx context.Context, log *slog.Logger) {
	sweepCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	count, err := s.outbox.Sweep(sweepCtx, MaxSweepBatch)
	cancel()
	if err != nil && ctx.Err() == nil {
		log.ErrorContext(ctx, "email outbox cleanup failed", "error_type", fmt.Sprintf("%T", err))
	} else if count > 0 {
		log.InfoContext(ctx, "expired email outbox rows cleared", "count", count)
		if s.observer != nil {
			s.observer.RecordTerminalFailures(ctx, uint64(count))
		}
	}
	if ctx.Err() == nil {
		s.refreshOutboxStats(ctx, log)
	}
}

func (s *Service) refreshOutboxStats(ctx context.Context, log *slog.Logger) {
	statsCtx, cancel := context.WithTimeout(ctx, operationTimeout)
	stats, err := s.outbox.Stats(statsCtx)
	cancel()
	if err != nil {
		if s.observer != nil {
			s.observer.RecordOutboxStatsFailure(ctx)
		}
		if ctx.Err() == nil {
			logOutboxError(log, ctx, slog.LevelError, "email outbox metrics refresh failed", "", err)
		}
		return
	}
	if s.observer != nil {
		s.observer.RecordOutboxStats(ctx, stats, time.Now().UTC())
	}
}

func (s *Service) recordDelivery(ctx context.Context, outcome DeliveryOutcome) {
	if s.observer != nil {
		s.observer.RecordDelivery(ctx, outcome)
	}
}

func logOutboxError(log *slog.Logger, ctx context.Context, level slog.Level, message, id string, err error) {
	if log == nil || err == nil {
		return
	}
	attrs := make([]any, 0, 5)
	if id != "" {
		attrs = append(attrs, "message_id", id)
	}
	attrs = append(attrs, "error_type", fmt.Sprintf("%T", err))
	switch {
	case errors.Is(err, domain.ErrLeaseLost):
		attrs = append(attrs, "error_sentinel", domain.ErrLeaseLost.Error())
	case errors.Is(err, context.DeadlineExceeded):
		attrs = append(attrs, "error_sentinel", context.DeadlineExceeded.Error())
	case errors.Is(err, context.Canceled):
		attrs = append(attrs, "error_sentinel", context.Canceled.Error())
	}
	log.Log(ctx, level, message, attrs...)
}

func loadTemplates() (map[TemplateID]templateDefinition, error) {
	files := []struct {
		id        TemplateID
		subject   string
		name      string
		injectTTL bool
	}{
		{"security-alert", "KnowledgeCore security alert", "security-alert.tmpl", false},
		{TemplateEmailVerification, "Verify your email address", "email-verification.tmpl", true},
		{TemplatePasswordReset, "Reset your password", "password-reset.tmpl", true},
		{TemplateOrganizationInvite, "Organization invitation", "organization-invitation.tmpl", false},
	}
	loaded := make(map[TemplateID]templateDefinition, len(files))
	for _, file := range files {
		body, err := fs.ReadFile(templateFiles, "templates/"+file.name)
		if err != nil {
			return nil, err
		}
		parsed, err := template.New(file.name).Option("missingkey=error").Parse(string(body))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", file.name, err)
		}
		loaded[file.id] = templateDefinition{subject: file.subject, body: parsed, injectTTL: file.injectTTL}
		variables := map[string]string{"action_url": "https://example.invalid/action"}
		if file.injectTTL {
			variables["ttl"] = "1 hour"
		}
		var smoke bytes.Buffer
		if err := parsed.Execute(&smoke, variables); err != nil {
			return nil, fmt.Errorf("validate %s template: %w", file.name, err)
		}
	}
	return loaded, nil
}

// formatTTL renders a positive whole-minute duration without rounding away part of the expiry window.
// Parameters contain the exact expiry interval. Returns a natural English duration or ErrUnsupportedExpiry when it cannot be represented exactly in whole minutes.
// formatTTL 将正的整分钟时长转换为自然文案，且不会把过期窗口的小数部分向下取整。
// 参数为精确有效时长；返回英文自然时长，无法精确表示为整分钟时返回 ErrUnsupportedExpiry。
func formatTTL(duration time.Duration) (string, error) {
	if duration <= 0 || duration%time.Minute != 0 {
		return "", ErrUnsupportedExpiry
	}
	minutes := int64(duration / time.Minute)
	hours, remainingMinutes := minutes/60, minutes%60
	if hours == 0 {
		return pluralize(minutes, "minute"), nil
	}
	if remainingMinutes == 0 {
		return pluralize(hours, "hour"), nil
	}
	return pluralize(hours, "hour") + " and " + pluralize(remainingMinutes, "minute"), nil
}

// pluralize formats one duration unit with the matching English singular or plural form.
// Parameters are a non-negative unit count and its singular English name. Returns the formatted count and unit.
// pluralize 根据数量生成英文单数或复数单位文案。
// 参数为非负数量和英文单数单位名；返回格式化后的数量与单位。
func pluralize(value int64, unit string) string {
	if value == 1 {
		return fmt.Sprintf("%d %s", value, unit)
	}
	return fmt.Sprintf("%d %ss", value, unit)
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

//go:embed templates/*.tmpl
var templateFiles embed.FS
