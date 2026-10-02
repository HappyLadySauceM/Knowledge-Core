// Package application coordinates identity use cases through explicit ports.
// Package application 通过明确的端口编排身份用例。
package application

import (
	"context"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
)

type User = domain.User
type Session = domain.Session
type Token = domain.ActionToken
type OutboxMessage struct {
	ID, Recipient, Subject, Body string
	AvailableAt, ExpiresAt       int64
	Attempts                     int
}
type LoginRecord struct {
	User         User
	PasswordHash string
}
type OAuthFlow struct {
	Intent, UserID, SessionID, Verifier, BrowserHash string
	ExpiresAt                                        int64
}

// Store is the transactional persistence boundary for identity aggregates.
// Store 是身份聚合的事务持久化边界。
type Store interface {
	EmailExists(context.Context, string) (bool, error)
	CreateTokenAndMail(context.Context, Token, OutboxMessage) error
	ConsumeRegistration(context.Context, string, string, string, string) (User, error)
	LoginRecord(context.Context, string) (LoginRecord, error)
	LoginRecordByID(context.Context, string) (LoginRecord, error)
	CreateSession(context.Context, User, Session) error
	Authenticate(context.Context, string, int64) (Session, User, error)
	TouchSession(context.Context, string, int64) error
	SetSessionCSRF(context.Context, string, string) error
	RevokeSession(context.Context, string, string, int64) error
	RevokeAll(context.Context, string, int64) error
	ListSessions(context.Context, string, int64) ([]Session, error)
	User(context.Context, string) (User, error)
	RequestReset(context.Context, string, Token, OutboxMessage) error
	ResetPassword(context.Context, string, string, int64) (string, error)
	ChangePassword(context.Context, string, string, int64, string, int64) error
	ClaimMail(context.Context, int64) (*OutboxMessage, error)
	CompleteMail(context.Context, string) error
	RetryMail(context.Context, string, int64) error
	CreateGitHubUser(context.Context, string, string, string, string, int64) (User, error)
	FindGitHubUser(context.Context, string) (User, error)
	LinkGitHub(context.Context, string, string, string) (int64, error)
	UnlinkGitHub(context.Context, string) error
	SaveOAuthFlow(context.Context, string, OAuthFlow) error
	ConsumeOAuthFlow(context.Context, string) (OAuthFlow, error)
}

// Mailer delivers messages using a bounded context-aware transport.
// Mailer 使用有界且支持 context 的传输发送邮件。
type Mailer interface {
	Send(context.Context, string, string, string) error
}

// GitHubProfile contains only identity claims required to establish a local account.
// GitHubProfile 只包含建立本地账号所需的身份声明。
type GitHubProfile struct {
	Subject, Email, Name string
	EmailVerified        bool
}

// GitHubProvider implements the authorization-code flow and profile lookup.
// GitHubProvider 实现授权码流程及身份信息查询。
type GitHubProvider interface {
	AuthorizationURL(state, challenge string) (string, error)
	Exchange(context.Context, string, string, string) (GitHubProfile, error)
}
