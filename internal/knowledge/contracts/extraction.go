package contracts

import "context"

type ExtractionRequest struct {
	OrganizationID, ExtractionID, InitiatorID, AgentID string
	SkillIDs                                           []string
}
type ExtractionDomain struct {
	ID, Name, Policy string
	Aliases          []string
	Version          int64
}
type ExtractionReference struct {
	Kind, ID string
	Revision int64
}
type ExtractionSource struct {
	GroupID    string
	MessageIDs []string
	References []ExtractionReference
}
type ExtractionContext struct {
	AdditionalSources                                                   []ExtractionSource
	OrganizationID, ExtractionID, InitiatorID, AgentID, GroupID, Window string
	SourceGroups, AssetIDs                                              []string
	Domains                                                             []ExtractionDomain
}
type ExtractionOutcome struct {
	Status, Reason string
	CandidateIDs   []string
}

// Extractions keeps parsing and candidate publication in the owning context and caller's transaction.
// Extractions 将结构化解析及候选登记留在知识上下文，并绑定调用者的提交事务。
type Extractions interface {
	CaptureExtraction(context.Context, ExtractionRequest) (ExtractionContext, error)
	CheckExtraction(context.Context, ExtractionContext, string) error
	LinkExtraction(context.Context, ExtractionContext, string) error
	CompleteExtraction(context.Context, ExtractionContext, string, string, string, string) (ExtractionOutcome, error)
}
