package application

import (
	"context"
	"errors"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"time"
)

var (
	ErrInvalid     = domain.ErrInvalid
	ErrForbidden   = domain.ErrForbidden
	ErrNotFound    = domain.ErrNotFound
	ErrConflict    = domain.ErrConflict
	ErrUnavailable = errors.New("Agent reply execution is not available")
)

type Query struct {
	OrganizationID, ActorID, GroupID, Search string
	Offset, Limit                            int
	Before                                   int64
}
type Participant struct{ ID, Kind string }
type Reference struct {
	Kind, ID string
	Revision int64
}
type GroupCommand struct {
	OrganizationID, ActorID, ID, Name, Avatar, Announcement string
	Participants                                            []Participant
	ExpectedVersion                                         int64
}
type GroupReferencesCommand struct {
	OrganizationID, ActorID, GroupID string
	ExpectedVersion                  int64
	References                       []Reference
}
type GroupView struct {
	ID, OrganizationID, OwnerID, Name, Avatar, Announcement string
	Participants                                            []Participant
	Version, LastSequence, ReadSequence                     int64
	References                                              []Reference
}
type MessageView struct {
	ID, GroupID, AuthorID, AuthorKind, Body, ReplyToID, RunID string
	Sequence                                                  int64
	CreatedAt                                                 time.Time
	References                                                []Reference
	Mentions                                                  []Participant
	SourceGroups                                              []string
	ReplyRunIDs                                               []string
}
type MessageCommand struct {
	OrganizationID, ActorID, GroupID, Body, ReplyToID string
	// ClientKey is an optional caller-supplied idempotency token for human messages.
	// ClientKey 是人类消息可选的调用方幂等键。
	ClientKey  string
	References []Reference
	Mentions   []Participant
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Repository interface {
	LockAccess(context.Context, string, bool) error
	Group(context.Context, string, string, bool) (domain.Group, error)
	InsertGroup(context.Context, domain.Group) error
	SaveGroup(context.Context, domain.Group, int64) error
	Groups(context.Context, Query) ([]GroupView, error)
	GroupCount(context.Context, string) (int64, error)
	GroupReferences(context.Context, string, string) ([]Reference, error)
	ReplaceGroupReferences(context.Context, string, string, []Reference) error
	ReadableGroups(context.Context, string, string) ([]string, error)
	NextSequence(context.Context, string, string) (int64, error)
	InsertMessage(context.Context, domain.Message, ...string) error
	Message(context.Context, string, string, string) (domain.Message, error)
	MessageByRun(context.Context, string, string) (domain.Message, error)
	MessageByKey(context.Context, string, string, string, string) (domain.Message, error)
	LinkReply(context.Context, string, string, string, string, string) error
	ReplyRuns(context.Context, string, string, string) ([]string, error)
	Messages(context.Context, Query) ([]domain.Message, error)
	HumanWindow(context.Context, string, string, int64, int) ([]domain.Message, error)
	LatestHuman(context.Context, string, string) (domain.Message, bool, error)
	ReadSequence(context.Context, string, string, string) (int64, error)
	MarkRead(context.Context, string, string, string, int64) error
	LastSequence(context.Context, string, string) (int64, error)
}
type Transaction struct {
	Documents   content.Documents
	Assets      media.AssetReader
	References  media.References
	Store       Repository
	Memberships organization.MembershipReader
	Agents      agent.RuntimeReader
	Queue       execution.ReplyQueue
	Audit       AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
