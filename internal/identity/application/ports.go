// Package application coordinates identity use cases through explicit ports.
// Package application 通过明确端口编排身份用例。
package application

import (
	"context"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/internal/identity/domain"
	notification "github.com/HappyLadySauceM/Knowledge-Core/internal/notification/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

// User and Session are application results, independent of aggregate state.
// User 和 Session 是应用结果，独立于聚合状态。
type User struct {
	ID, Username, Email, DisplayName, Status string
	EmailVerifiedAt                          *int64
	SecurityVersion                          int64
	MustChangePassword                       bool
}
type Session struct {
	IP, Device                      string
	ID, UserID                      string
	AuthTime, ExpiresAt, LastSeenAt int64
	CSRFHash                        string
}
type AuthenticationResult struct {
	User                    User
	Session                 Session
	SessionToken, CSRFToken string
}
type LoginCommand struct {
	Source                               Source
	Identifier, Password, PreviousCookie string
}
type ChangePasswordCommand struct {
	Source                               Source
	UserID, CurrentPassword, NewPassword string
}
type SetUsernameCommand struct {
	UserID, Username string
	// ExpectedVersion is the SecurityVersion observed by the caller for optimistic concurrency.
	// ExpectedVersion 是调用方观察到的 SecurityVersion，用于乐观并发控制。
	ExpectedVersion int64
}
type ConfirmRegistrationCommand struct{ Token, Password, DisplayName string }
type ResetPasswordCommand struct {
	Source          Source
	Token, Password string
}
type ReauthenticateCommand struct {
	Source                      Source
	UserID, SessionID, Password string
}
type RevokeSessionCommand struct{ UserID, SessionID string }
type BeginGitHubCommand struct {
	Intent, UserID, SessionID string
	AuthTime                  int64
}
type CompleteGitHubCommand struct{ Code, State, Browser, Cookie string }
type UnlinkGitHubCommand struct {
	UserID   string
	AuthTime int64
}
type OAuthFlow struct {
	Provider                                         string
	Version                                          int64
	Intent, UserID, SessionID, Verifier, BrowserHash string
	ExpiresAt                                        int64
}

// AccountRepository persists the aggregate including its credentials; updates require a transaction account lock.
// AccountRepository 保存包括凭据在内的聚合；更新要求事务账号锁。
type AccountRepository interface {
	HasAccounts(context.Context) (bool, error)
	LockEmail(context.Context, string) error
	Account(context.Context, string, bool) (domain.Account, error)
	AccountByEmail(context.Context, string) (domain.Account, error)
	AccountByUsername(context.Context, string) (domain.Account, error)
	AccountByExternal(context.Context, string, string) (domain.Account, error)
	InsertAccount(context.Context, domain.Account) error
	SaveAccount(context.Context, domain.Account) error
}

// SessionRepository keeps sessions independent; ActiveSessions returns only current-version live sessions.
// SessionRepository 保持会话独立；ActiveSessions 仅返回当前版本的有效会话。
type SessionRepository interface {
	Session(context.Context, string, bool) (domain.Session, error)
	SessionByDigest(context.Context, string) (domain.Session, error)
	ActiveSessions(context.Context, string, time.Time, time.Duration) ([]domain.Session, error)
	InsertSession(context.Context, domain.Session) error
	SaveSession(context.Context, domain.Session) error
}

// TokenRepository provides locking reads and conditional consumption within the calling transaction.
// TokenRepository 在调用方事务内提供锁定读取与条件消费。
type TokenRepository interface {
	Token(context.Context, string, bool) (domain.ActionToken, error)
	InsertToken(context.Context, domain.ActionToken) error
	SaveToken(context.Context, domain.ActionToken) error
	InvalidateTokens(context.Context, string, domain.TokenPurpose, time.Time) error
}
type FlowStore interface {
	SaveOAuthFlow(context.Context, string, OAuthFlow) error
	ConsumeOAuthFlow(context.Context, string) (OAuthFlow, error)
}

// AuditRecord carries the neutral identifiers of a completed identity action.
// AuditRecord 携带已完成的身份操作的中立标识。
type AuditRecord struct{ ActorID, Action, TargetID string }

// AuditWriter appends completed identity actions inside the caller's transaction.
// AuditWriter 在调用方事务内追加已完成的身份操作记录。
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}

// Transaction contains repositories and queue adapters bound to one transaction.
// Transaction 包含绑定同一事务的仓储与队列适配器。
type Transaction struct {
	Profiles            ProfileRepository
	InitialOrganization organization.Initializer
	Accounts            AccountRepository
	Sessions            SessionRepository
	Tokens              TokenRepository
	Emails              notification.EmailQueue
	// Audit is optional; identity actions that need traceability record through it when present.
	// Audit 可选；需要追溯的身份操作在其存在时通过它记录。
	Audit AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type PasswordHasher interface {
	Hash(context.Context, string) (string, error)
	Verify(context.Context, string, string) (bool, error)
}
type Tracer interface {
	Start(context.Context, string) (context.Context, func(error))
}

type Dependencies struct {
	Security      SecurityStore
	State         AtomicState
	Access        *AccessConfig
	Profiles      ProfileRepository
	Tracer        Tracer
	Accounts      AccountRepository
	Sessions      SessionRepository
	Tokens        TokenRepository
	Flows         FlowStore
	Work          UnitOfWork
	Passwords     PasswordHasher
	EmailPreparer notification.EmailPreparer
	GitHub        GitHubProvider
}
type GitHubProfile struct {
	Subject, Email, Name string
	EmailVerified        bool
}
type GitHubProvider interface {
	AuthorizationURL(string, string) (string, error)
	Exchange(context.Context, string, string, string) (GitHubProfile, error)
}
