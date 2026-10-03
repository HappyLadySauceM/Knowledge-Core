// Package domain defines notification templates, delivery commands, and retry policy.
// Package domain 定义通知模板、投递命令与重试策略。
package domain

import (
	"errors"
	"net/mail"
	"net/url"
	"strings"
	"time"
)

// TemplateID identifies one notification template owned by this context.
// TemplateID 标识由本上下文管理的通知模板。
type TemplateID string

const (
	// TemplateEmailVerification identifies the mailbox verification message.
	// TemplateEmailVerification 标识邮箱验证邮件。
	TemplateEmailVerification TemplateID = "email-verification"
	// TemplatePasswordReset identifies the password recovery message.
	// TemplatePasswordReset 标识密码找回邮件。
	TemplatePasswordReset TemplateID = "password-reset"
	// TemplateOrganizationInvite identifies the organization invitation message.
	// TemplateOrganizationInvite 标识组织邀请邮件。
	TemplateOrganizationInvite TemplateID = "organization-invitation"

	// MaxDeliveryAttempts includes the initial send and all retries.
	// MaxDeliveryAttempts 包含首次发送和后续重试的总尝试次数。
	MaxDeliveryAttempts = 6
)

var (
	// ErrInvalidEmailCommand indicates malformed recipient, timing, or template data.
	// ErrInvalidEmailCommand 表示收件人、时间或模板数据无效。
	ErrInvalidEmailCommand = errors.New("invalid email command")
	// ErrLeaseLost indicates an outbox delivery no longer owns its database lease.
	// ErrLeaseLost 表示发件箱投递已不再拥有数据库租约。
	ErrLeaseLost = errors.New("notification outbox lease lost")
)

var retryDelays = [...]time.Duration{30 * time.Second, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute}

// EmailCommand contains business data required to render a fixed email template.
// EmailCommand 包含渲染固定邮件模板所需的业务数据。
type EmailCommand struct {
	Template    TemplateID
	Recipient   string
	Variables   map[string]string
	AvailableAt time.Time
	ExpiresAt   time.Time
}

// Validate enforces the recipient, URL, and expiry invariants before a message is rendered.
// Validate 在渲染邮件前检查收件人、链接和有效期约束。
// Variables deliberately accepts only action_url; the notification application derives ttl from the persisted expiry window.
// Variables 有意仅接受 action_url；有效期文案 ttl 由通知应用层根据实际过期时间计算。
func (c EmailCommand) Validate(now time.Time) error {
	address, err := mail.ParseAddress(c.Recipient)
	if err != nil || address.Address != c.Recipient || len(c.Recipient) > 254 {
		return ErrInvalidEmailCommand
	}
	if c.AvailableAt.IsZero() || c.ExpiresAt.IsZero() || !c.ExpiresAt.After(c.AvailableAt) || !c.ExpiresAt.After(now) {
		return ErrInvalidEmailCommand
	}
	if len(c.Variables) != 1 || strings.TrimSpace(c.Variables["action_url"]) == "" || len(c.Variables["action_url"]) > 4096 || strings.ContainsAny(c.Variables["action_url"], "\r\n") {
		return ErrInvalidEmailCommand
	}
	link, err := url.ParseRequestURI(c.Variables["action_url"])
	if err != nil || link.Host == "" || (link.Scheme != "https" && !(link.Scheme == "http" && (link.Hostname() == "localhost" || link.Hostname() == "127.0.0.1"))) {
		return ErrInvalidEmailCommand
	}
	return nil
}

// PreparedEmail is an encrypted email payload ready for atomic outbox insertion.
// PreparedEmail 是可在事务中原子写入发件箱的加密邮件载荷。
type PreparedEmail struct {
	ID, Recipient, Subject, Ciphertext string
	AvailableAt, ExpiresAt             time.Time
}

// OutboxMessage is a claimed delivery whose attempt count includes the current attempt.
// OutboxMessage 是已认领的投递任务，尝试次数包含当前这次投递。
type OutboxMessage struct {
	ID, Recipient, Subject, Ciphertext string
	LeaseRemaining, ExpiresIn          time.Duration
	Attempts                           int
}

// RetryDelay returns the bounded delay before the next retry for a failed attempt.
// RetryDelay 返回失败尝试后下一次重试的有界等待时间。
func RetryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	if attempt > len(retryDelays) {
		attempt = len(retryDelays)
	}
	return retryDelays[attempt-1]
}
