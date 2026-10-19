package v1

type KnowledgeDomainRequest struct {
	Name            string   `json:"name" binding:"required"`
	Description     string   `json:"description"`
	Aliases         []string `json:"aliases"`
	Maintainers     []string `json:"maintainers"`
	Policy          string   `json:"policy"`
	Archived        bool     `json:"archived"`
	ExpectedVersion int64    `json:"expected_version"`
}
type KnowledgeDomainResponse struct {
	ID             string   `json:"id"`
	OrganizationID string   `json:"organization_id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Aliases        []string `json:"aliases"`
	Maintainers    []string `json:"maintainers"`
	Policy         string   `json:"policy"`
	Archived       bool     `json:"archived"`
	Version        int64    `json:"version"`
}
type KnowledgeSource struct {
	GroupID    string             `json:"group_id"`
	MessageIDs []string           `json:"message_ids"`
	References []MessageReference `json:"references"`
}
type KnowledgeFragment struct {
	ID               string   `json:"id"`
	Title            string   `json:"title"`
	Text             string   `json:"text"`
	SourceMessageIDs []string `json:"source_message_ids"`
}
type KnowledgeContent struct {
	Conclusion string              `json:"conclusion"`
	Evidence   string              `json:"evidence"`
	Scope      string              `json:"scope"`
	Example    string              `json:"example"`
	Questions  []string            `json:"questions"`
	Fragments  []KnowledgeFragment `json:"fragments"`
}
type KnowledgeBase struct {
	KnowledgeID string `json:"knowledge_id"`
	SkillID     string `json:"skill_id"`
	Knowledge   int64  `json:"knowledge"`
	Document    int64  `json:"document"`
	Skill       int64  `json:"skill"`
	Domain      int64  `json:"domain"`
}
type KnowledgeApplied struct {
	KnowledgeID  string `json:"knowledge_id"`
	SkillID      string `json:"skill_id"`
	Knowledge    int64  `json:"knowledge"`
	Document     int64  `json:"document"`
	Skill        int64  `json:"skill"`
	FromDocument int64  `json:"from_document"`
}
type KnowledgeCandidateRequest struct {
	DomainID         string            `json:"domain_id"`
	KnowledgeID      string            `json:"knowledge_id"`
	SkillID          string            `json:"skill_id"`
	Change           string            `json:"change"`
	Reason           string            `json:"reason"`
	SkillInstruction string            `json:"skill_instruction"`
	Content          KnowledgeContent  `json:"content"`
	Sources          []KnowledgeSource `json:"sources"`
}
type KnowledgeCandidateResponse struct {
	ID               string            `json:"id"`
	OrganizationID   string            `json:"organization_id"`
	DomainID         string            `json:"domain_id"`
	InitiatorID      string            `json:"initiator_id"`
	Change           string            `json:"change"`
	Reason           string            `json:"reason"`
	Status           string            `json:"status"`
	ReviewReason     string            `json:"review_reason"`
	SkillInstruction string            `json:"skill_instruction"`
	Content          KnowledgeContent  `json:"content"`
	Sources          []KnowledgeSource `json:"sources"`
	Base             KnowledgeBase     `json:"base"`
	Applied          KnowledgeApplied  `json:"applied"`
	Version          int64             `json:"version"`
	KnowledgeApplied bool              `json:"knowledge_applied"`
	Edited           bool              `json:"edited"`
	SkillEdited      bool              `json:"skill_edited"`
}
type KnowledgeReviewRequest struct {
	ExpectedVersion int64 `json:"expected_version" binding:"required,min=1"`
	WithSkill       bool  `json:"with_skill"`
}
type KnowledgeCandidateEditRequest struct {
	ExpectedVersion  int64             `json:"expected_version" binding:"required,min=1"`
	Content          *KnowledgeContent `json:"content"`
	SkillInstruction *string           `json:"skill_instruction"`
}
type KnowledgeCandidateRecheckRequest struct {
	ExpectedVersion int64  `json:"expected_version" binding:"required,min=1"`
	DomainID        string `json:"domain_id" binding:"required"`
	KnowledgeID     string `json:"knowledge_id"`
	SkillID         string `json:"skill_id"`
}
type KnowledgeRejectRequest struct {
	ExpectedVersion int64  `json:"expected_version" binding:"required,min=1"`
	Reason          string `json:"reason" binding:"required"`
}
type KnowledgeEntryResponse struct {
	ID               string            `json:"id"`
	OrganizationID   string            `json:"organization_id"`
	DomainID         string            `json:"domain_id"`
	DocumentID       string            `json:"document_id"`
	Title            string            `json:"title"`
	Status           string            `json:"status"`
	Version          int64             `json:"version"`
	Revision         int64             `json:"revision"`
	DocumentRevision int64             `json:"document_revision"`
	Helpful          int64             `json:"helpful"`
	Content          KnowledgeContent  `json:"content"`
	Sources          []KnowledgeSource `json:"sources"`
}
type KnowledgeVersionResponse struct {
	Version          int64            `json:"version"`
	DocumentRevision int64            `json:"document_revision"`
	Content          KnowledgeContent `json:"content"`
}
type KnowledgePin struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
}
type KnowledgeSkillRequest struct {
	DomainID        string         `json:"domain_id" binding:"required"`
	Name            string         `json:"name" binding:"required"`
	Description     string         `json:"description"`
	Instruction     string         `json:"instruction" binding:"required"`
	Knowledge       []KnowledgePin `json:"knowledge"`
	ExpectedVersion int64          `json:"expected_version"`
}
type KnowledgeSkillResponse struct {
	ID             string            `json:"id"`
	OrganizationID string            `json:"organization_id"`
	DomainID       string            `json:"domain_id"`
	Name           string            `json:"name"`
	Description    string            `json:"description"`
	Instruction    string            `json:"instruction"`
	Status         string            `json:"status"`
	Builtin        bool              `json:"builtin"`
	Version        int64             `json:"version"`
	Revision       int64             `json:"revision"`
	Knowledge      []KnowledgePin    `json:"knowledge"`
	Sources        []KnowledgeSource `json:"sources"`
}
type KnowledgeStatusRequest struct {
	ExpectedVersion int64  `json:"expected_version" binding:"required,min=1"`
	Status          string `json:"status" binding:"required,oneof=active disabled"`
}
type KnowledgeRestoreRequest struct {
	ExpectedVersion          int64 `json:"expected_version" binding:"required,min=1"`
	Revision                 int64 `json:"revision" binding:"required,min=1"`
	ExpectedDocumentRevision int64 `json:"expected_document_revision"`
	ExpectedDocumentVersion  int64 `json:"expected_document_version"`
	ConfirmIndependentEdit   bool  `json:"confirm_independent_edit"`
}
type KnowledgeFeedbackRequest struct {
	Revision int64  `json:"revision" binding:"required,min=1"`
	Helpful  bool   `json:"helpful"`
	Reason   string `json:"reason"`
	SkillID  string `json:"skill_id"`
}
type KnowledgeFeedbackResponse struct {
	ID          string `json:"id"`
	ActorID     string `json:"actor_id"`
	Reason      string `json:"reason"`
	CandidateID string `json:"candidate_id"`
	Revision    int64  `json:"revision"`
	Helpful     bool   `json:"helpful"`
	CreatedAt   int64  `json:"created_at"`
}
type KnowledgeExtractionConfigurationRequest struct {
	AgentID         string `json:"agent_id" binding:"required"`
	ExpectedVersion int64  `json:"expected_version" binding:"min=0"`
}
type KnowledgeExtractionConfigurationResponse struct {
	AgentID   string `json:"agent_id"`
	UpdatedBy string `json:"updated_by"`
	Version   int64  `json:"version"`
}
type KnowledgeQuietWindowRequest struct {
	Enabled         bool  `json:"enabled"`
	ExpectedVersion int64 `json:"expected_version" binding:"min=0"`
}
type KnowledgeQuietWindowResponse struct {
	GroupID      string `json:"group_id"`
	AuthorizerID string `json:"authorizer_id"`
	Enabled      bool   `json:"enabled"`
	Version      int64  `json:"version"`
}
type KnowledgeExtractionRequest struct {
	GroupID string `json:"group_id" binding:"required"`
	Trigger string `json:"trigger" binding:"required,oneof=manual quiet"`
}
type KnowledgeExtractionResponse struct {
	ID           string   `json:"id"`
	GroupID      string   `json:"group_id"`
	InitiatorID  string   `json:"initiator_id"`
	AgentID      string   `json:"agent_id"`
	RunID        string   `json:"run_id"`
	Trigger      string   `json:"trigger"`
	Status       string   `json:"status"`
	Failure      string   `json:"failure"`
	After        int64    `json:"after"`
	Through      int64    `json:"through"`
	Version      int64    `json:"version"`
	MessageIDs   []string `json:"message_ids"`
	CandidateIDs []string `json:"candidate_ids"`
	CreatedAt    int64    `json:"created_at"`
	FinishedAt   int64    `json:"finished_at"`
}
