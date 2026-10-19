package application

import (
	"context"
	"time"

	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

var (
	ErrInvalid     = domain.ErrInvalid
	ErrForbidden   = domain.ErrForbidden
	ErrConflict    = domain.ErrConflict
	ErrNotFound    = domain.ErrNotFound
	ErrUnavailable = domain.ErrUnavailable
)

type Query struct {
	ActorID, OrganizationID, ID, DomainID, Status, Search string
	Offset, Limit                                         int
	ReadableGroups                                        []string
}
type DomainView struct {
	ID, OrganizationID, Name, Description, Policy string
	Aliases, Maintainers                          []string
	Archived                                      bool
	Version                                       int64
}
type DomainCommand struct {
	ActorID, OrganizationID, ID, Name, Description, Policy string
	Aliases, Maintainers                                   []string
	Archived                                               bool
	ExpectedVersion                                        int64
}
type Reference struct {
	Kind, ID string
	Revision int64
}
type Source struct {
	GroupID    string
	MessageIDs []string
	References []Reference
}
type Fragment struct {
	ID, Title, Text  string
	SourceMessageIDs []string
}
type Content struct {
	Conclusion, Evidence, Scope, Example string
	Questions                            []string
	Fragments                            []Fragment
}
type Base struct {
	KnowledgeID, SkillID               string
	Knowledge, Document, Skill, Domain int64
}
type Applied struct {
	KnowledgeID, SkillID                     string
	Knowledge, Document, Skill, FromDocument int64
}
type CandidateView struct {
	ID, OrganizationID, DomainID, InitiatorID, Change, Reason, Status, ReviewReason, SkillInstruction string
	Content                                                                                           Content
	Sources                                                                                           []Source
	Base                                                                                              Base
	Applied                                                                                           Applied
	Version                                                                                           int64
	KnowledgeApplied, Edited, SkillEdited                                                             bool
}
type CandidateCommand struct {
	ActorID, OrganizationID, DomainID, KnowledgeID, SkillID, Change, Reason, SkillInstruction string
	Content                                                                                   Content
	Sources                                                                                   []Source
}
type ReviewCommand struct {
	ActorID, OrganizationID, ID string
	ExpectedVersion             int64
	WithSkill                   bool
}
type CandidateEditCommand struct {
	ActorID, OrganizationID, ID string
	ExpectedVersion             int64
	Content                     *Content
	SkillInstruction            *string
}
type CandidateRecheckCommand struct {
	ActorID, OrganizationID, ID, DomainID, KnowledgeID, SkillID string
	ExpectedVersion                                             int64
}
type CandidateRejectCommand struct {
	ActorID, OrganizationID, ID, Reason string
	ExpectedVersion                     int64
}
type EntryView struct {
	ID, OrganizationID, DomainID, DocumentID, Title, Status string
	Version, Revision, DocumentRevision, Helpful            int64
	Content                                                 Content
	Sources                                                 []Source
}
type VersionView struct {
	Version, DocumentRevision int64
	Content                   Content
}
type Pin struct {
	ID      string
	Version int64
}
type SkillView struct {
	ID, OrganizationID, DomainID, Name, Description, Instruction, Status string
	Version, Revision                                                    int64
	Builtin                                                              bool
	Knowledge                                                            []Pin
	Sources                                                              []Source
}
type StatusCommand struct {
	ActorID, OrganizationID, ID, Status string
	ExpectedVersion                     int64
}
type RestoreCommand struct {
	ActorID, OrganizationID, ID                                                  string
	ExpectedVersion, Revision, ExpectedDocumentRevision, ExpectedDocumentVersion int64
	ConfirmIndependentEdit                                                       bool
}
type SkillCommand struct {
	ActorID, OrganizationID, ID, DomainID, Name, Description, Instruction string
	ExpectedVersion                                                       int64
	Knowledge                                                             []Pin
}
type FeedbackCommand struct {
	ActorID, OrganizationID, ID, Reason, SkillID string
	Revision                                     int64
	Helpful                                      bool
}
type FeedbackView struct {
	ID, ActorID, Reason, CandidateID string
	Revision                         int64
	Helpful                          bool
	CreatedAt                        int64
}
type AuditRecord struct{ OrganizationID, ActorID, Action, TargetID string }
type AuditWriter interface {
	Record(context.Context, AuditRecord) error
}
type Repository interface {
	LockCatalog(context.Context, string, bool) error
	ExtractionConfiguration(context.Context, string) (domain.ExtractionConfiguration, error)
	SaveExtractionConfiguration(context.Context, domain.ExtractionConfiguration, int64) error
	QuietWindow(context.Context, string, string) (domain.QuietWindow, error)
	SaveQuietWindow(context.Context, domain.QuietWindow, int64) error
	DueQuietWindows(context.Context, time.Time, int, int) ([]QuietWindowCandidate, error)
	Extraction(context.Context, string, string) (domain.Extraction, error)
	SaveExtraction(context.Context, domain.Extraction, int64) error
	Extractions(context.Context, Query) ([]domain.Extraction, error)
	ExtractionCursor(context.Context, string, string) (int64, error)
	AdvanceExtractionCursor(context.Context, string, string, int64) error
	Domain(context.Context, string, string) (domain.Domain, error)
	DomainHasKnowledge(context.Context, string, string) (bool, error)
	Domains(context.Context, Query) ([]domain.Domain, error)
	SaveDomain(context.Context, domain.Domain, int64) error
	Entry(context.Context, string, string) (domain.Entry, error)
	Entries(context.Context, Query) ([]domain.Entry, error)
	Versions(context.Context, Query) ([]domain.KnowledgeVersion, error)
	SaveEntry(context.Context, domain.Entry, int64) error
	Version(context.Context, string, string, int64) (domain.KnowledgeVersion, error)
	InsertVersion(context.Context, string, domain.KnowledgeVersion) error
	Skill(context.Context, string, string) (domain.Skill, error)
	Skills(context.Context, Query) ([]domain.Skill, error)
	SkillVersion(context.Context, string, string, int64) (domain.Skill, error)
	SkillVersions(context.Context, Query) ([]domain.Skill, error)
	SaveSkill(context.Context, domain.Skill, int64) error
	InsertSkillVersion(context.Context, domain.Skill) error
	Candidate(context.Context, string, string) (domain.Candidate, error)
	SaveCandidate(context.Context, domain.Candidate, int64) error
	Candidates(context.Context, Query) ([]domain.Candidate, error)
	AppendSources(context.Context, string, string, string, string, []Source, []string) error
	SourceGroups(context.Context, string, string, string) ([]string, error)
	Sources(context.Context, string, string, string) ([]Source, error)
	Feedback(context.Context, string, string, int64, string, bool) (domain.Feedback, error)
	InsertFeedback(context.Context, domain.Feedback) error
	Feedbacks(context.Context, Query) ([]domain.Feedback, error)
	Helpful(context.Context, string, string) (int64, error)
}
type Transaction struct {
	Store       Repository
	Memberships organization.MembershipReader
	Sources     collaboration.SourceAccess
	Messages    collaboration.MessageSources
	Windows     collaboration.MessageWindows
	Agents      agent.RuntimeReader
	Queue       execution.ExtractionQueue
	Documents   content.Documents
	References  media.References
	Audit       AuditWriter
}
type UnitOfWork interface {
	Within(context.Context, func(Transaction) error) error
}
type Service struct{ work UnitOfWork }

func New(work UnitOfWork) *Service { return &Service{work: work} }
