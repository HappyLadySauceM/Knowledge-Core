package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

var (
	ErrInvalid     = domain.ErrInvalid
	ErrForbidden   = domain.ErrForbidden
	ErrNotFound    = domain.ErrNotFound
	ErrConflict    = domain.ErrConflict
	ErrReferenced  = domain.ErrReferenced
	ErrUnavailable = domain.ErrUnavailable
	ErrBudget      = domain.ErrBudget
)

type ConnectionView struct {
	ID, Name, Protocol, BaseURL string
	Models                      []string
	KeyConfigured               bool
	Version                     int64
}
type AgentView struct {
	ID, Name, Duty, Prompt, ConnectionID, Model string
	Enabled                                     bool
	Version                                     int64
	SkillIDs                                    []string
}
type ConnectionCommand struct {
	ActorID, OrganizationID, ID, Name, Protocol, BaseURL, APIKey string
	Models                                                       []string
	ExpectedVersion                                              int64
}
type AgentCommand struct {
	ActorID, OrganizationID, ID, Name, Duty, Prompt, ConnectionID, Model string
	Enabled                                                              bool
	ExpectedVersion                                                      int64
	SkillIDs                                                             []string
}
type Query struct {
	ActorID, OrganizationID string
	Offset, Limit           int
}
type Repository interface {
	Connection(context.Context, string, string) (domain.Connection, error)
	Connections(context.Context, string, int, int) ([]domain.Connection, error)
	SaveConnection(context.Context, domain.Connection, int64) error
	RemoveConnection(context.Context, string, string, int64) error
	ConnectionModelsInUse(context.Context, string, string) ([]string, error)
	Agent(context.Context, string, string) (domain.Agent, error)
	InspectAgent(context.Context, string, string) (domain.Agent, error)
	Agents(context.Context, string, int, int) ([]domain.Agent, error)
	SaveAgent(context.Context, domain.Agent, int64) error
	ConnectionVersion(context.Context, string, string, int64) (domain.Connection, error)
	AgentVersion(context.Context, string, string, int64) (domain.Agent, error)
	DisabledSince(context.Context, string, string, int64) (bool, error)
}
type AuditWriter interface {
	Record(context.Context, string, string, string, string) error
}
type Transaction struct {
	Store       Repository
	Skills      knowledge.RuntimeSkills
	Memberships org.MembershipReader
	Audit       AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}

// Credentials use resource-bound authenticated encryption; plaintext is never persisted in a configuration snapshot.
// Credentials 使用绑定资源的认证加密；明文绝不持久化到配置快照。
type Credentials interface {
	Seal(string, string, string) (string, error)
	Open(string, string, string) (string, error)
}

// ModelGateway probes an already fixed configuration outside a database transaction.
// ModelGateway 在数据库事务外验证已经固定的配置。
type ModelGateway interface {
	Probe(context.Context, domain.Connection, string, string) (string, error)
}
type EndpointPolicy interface{ Validate(string) error }
