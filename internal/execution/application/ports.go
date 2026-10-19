package application

import (
	"context"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"time"
)

var (
	ErrInvalid   = domain.ErrInvalid
	ErrForbidden = domain.ErrForbidden
	ErrNotFound  = domain.ErrNotFound
	ErrConflict  = domain.ErrConflict
	ErrCapacity  = domain.ErrCapacity
	ErrLease     = domain.ErrLease
)

type Delegation struct {
	Kind, Action, Mode                           string
	Targets, DocumentReferences, AssetReferences []string
	ReplacementAssetID                           string
	AllowPublicReplacement                       bool
}
type MessageSource struct{ GroupID, MessageID string }
type TaskCommand struct {
	ActorID, OrganizationID, AgentID, Title, Instruction string
	Delegation                                           Delegation
	Source                                               MessageSource
}
type Query struct {
	ActorID, OrganizationID, ID, Status, Search string
	Offset, Limit                               int
	IncludeAll                                  bool
}
type TaskView struct {
	ID, OrganizationID, InitiatorID, AgentID, Title, Instruction string
	Delegation                                                   Delegation
	CreatedAt                                                    time.Time
	Latest                                                       *RunView
	Source                                                       MessageSource
}
type Snapshot struct {
	Extraction *knowledge.ExtractionContext
	Skills     *knowledge.SkillContext
	Reply      *collaboration.ReplyContext
	Message    *collaboration.MessageSource
	Runtime    agent.RuntimeSnapshot
	Documents  []content.Document
	Assets     []media.Asset
}
type RunView struct {
	ID, TaskID, Status, Output, Failure string
	Number, Fence                       int64
	CreatedAt, StartedAt, FinishedAt    time.Time
	Snapshot                            Snapshot
	Operations                          []Operation
	Artifacts                           []Artifact
}
type RunRecord struct {
	Run      domain.Run
	Snapshot Snapshot
}
type Operation struct {
	ID, Name, ArgumentsHash, Result, TargetID, TargetKind, Action string
	Revision, Version, Generation                                 int64
	CreatedAt                                                     time.Time
}
type Artifact struct {
	ID, Name, Arguments, ArgumentsHash, ImportedAssetID string
	CreatedAt                                           time.Time
}
type Checkpoint struct {
	ID   string
	Data []byte
}
type Timing struct {
	Kind, Clock string
	At          time.Time
	Weekday     int
}
type ScheduleCommand struct {
	Task   TaskCommand
	Timing Timing
}
type ScheduleMutation struct {
	ActorID, OrganizationID, ID, Action string
	ExpectedVersion                     int64
}
type ScheduleView struct {
	ID, TaskID, InitiatorID, Status, Title, AgentID string
	Version                                         int64
	Timing                                          Timing
	NextAt, CreatedAt                               time.Time
}
type Trigger struct {
	ScheduleID, RunID, Outcome, Reason string
	ScheduledAt, ProcessedAt           time.Time
}
type Repository interface {
	LockQueue(context.Context) error
	Counts(context.Context) (active, queued int64, err error)
	InsertTask(context.Context, domain.Task, bool) error
	Task(context.Context, string, string) (domain.Task, error)
	Tasks(context.Context, Query) ([]domain.Task, error)
	InsertRun(context.Context, domain.Run, Snapshot) error
	Run(context.Context, string, string) (RunRecord, error)
	Runs(context.Context, string, string, int, int) ([]RunRecord, error)
	Latest(context.Context, string, string) (RunRecord, error)
	NextRunNumber(context.Context, string) (int64, error)
	SaveRun(context.Context, domain.Run, int64) error
	Queued(context.Context, int) ([]RunRecord, error)
	Expired(context.Context, time.Time, int) ([]RunRecord, error)
	Operation(context.Context, string, string) (Operation, error)
	Operations(context.Context, string) ([]Operation, error)
	InsertOperation(context.Context, string, Operation) error
	Artifacts(context.Context, string) ([]Artifact, error)
	InsertArtifact(context.Context, string, Artifact) error
	ImportedAsset(context.Context, string, string) (string, error)
	InsertImport(context.Context, string, string, string) error
	Checkpoint(context.Context, string, string) ([]byte, bool, error)
	SaveCheckpoint(context.Context, string, string, []byte) error
	InsertSchedule(context.Context, domain.Schedule) error
	Schedule(context.Context, string, string) (domain.Schedule, error)
	Schedules(context.Context, Query) ([]domain.Schedule, error)
	DueSchedules(context.Context, time.Time, int) ([]domain.Schedule, error)
	SaveSchedule(context.Context, domain.Schedule, int64) error
	InsertTrigger(context.Context, Trigger) error
	Triggers(context.Context, string, int, int) ([]Trigger, error)
}
type AuditWriter interface {
	Record(context.Context, string, string, string, string) error
}
type Transaction struct {
	Store           Repository
	Memberships     org.MembershipReader
	Agents          agent.RuntimeReader
	Skills          knowledge.RuntimeSkills
	Extractions     knowledge.Extractions
	Replies         collaboration.Replies
	MessageSources  collaboration.MessageSources
	Documents       content.Documents
	Assets          media.Assets
	AssetReferences media.References
	Audit           AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type Limits struct {
	Concurrency, Capacity int64
	Lease, Timeout        time.Duration
}
