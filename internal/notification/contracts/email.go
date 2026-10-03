// Package contracts publishes notification preparation and transactional enqueue contracts.
// Package contracts 发布邮件准备和事务入队契约。
package contracts

import (
	"context"
	"time"
)

type TemplateID string

const (
	TemplateEmailVerification  TemplateID = "email-verification"
	TemplatePasswordReset      TemplateID = "password-reset"
	TemplateOrganizationInvite TemplateID = "organization-invitation"
)

type EmailCommand struct {
	Template               TemplateID
	Recipient              string
	Variables              map[string]string
	AvailableAt, ExpiresAt time.Time
}

type PreparedEmail struct {
	ID, Recipient, Subject, Ciphertext string
	AvailableAt, ExpiresAt             time.Time
}

// EmailPreparer performs rendering and encryption before business transactions.
// EmailPreparer 在业务事务前执行渲染与加密。
type EmailPreparer interface {
	Prepare(context.Context, EmailCommand) (PreparedEmail, error)
}

// EmailQueue appends intent through the transaction to which the adapter is bound.
// EmailQueue 通过适配器所绑定的事务追加邮件意图。
type EmailQueue interface {
	Enqueue(context.Context, PreparedEmail) error
}
