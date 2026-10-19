package v1

import "time"

type TaskDelegation struct {
	Kind                   string   `json:"kind"`
	Action                 string   `json:"action"`
	Mode                   string   `json:"mode"`
	Targets                []string `json:"targets"`
	DocumentReferences     []string `json:"document_references"`
	AssetReferences        []string `json:"asset_references"`
	ReplacementAssetID     string   `json:"replacement_asset_id"`
	AllowPublicReplacement bool     `json:"allow_public_replacement"`
}
type TaskMessageSource struct {
	GroupID   string `json:"group_id"`
	MessageID string `json:"message_id"`
}
type TaskRequest struct {
	MessageSource *TaskMessageSource `json:"message_source,omitempty"`
	AgentID       string             `json:"agent_id" binding:"required"`
	Title         string             `json:"title" binding:"required,max=200"`
	Instruction   string             `json:"instruction" binding:"required,max=8000"`
	Delegation    TaskDelegation     `json:"delegation"`
}
type TaskResponse struct {
	MessageSource  *TaskMessageSource `json:"message_source,omitempty"`
	ID             string             `json:"id"`
	OrganizationID string             `json:"organization_id"`
	InitiatorID    string             `json:"initiator_id"`
	AgentID        string             `json:"agent_id"`
	Title          string             `json:"title"`
	Instruction    string             `json:"instruction"`
	Delegation     TaskDelegation     `json:"delegation"`
	CreatedAt      time.Time          `json:"created_at"`
	Latest         *TaskRunResponse   `json:"latest"`
}
type RuntimeConfiguration struct {
	AgentID           string `json:"agent_id"`
	ConnectionID      string `json:"connection_id"`
	Name              string `json:"name"`
	Prompt            string `json:"prompt"`
	Model             string `json:"model"`
	AgentVersion      int64  `json:"agent_version"`
	ConnectionVersion int64  `json:"connection_version"`
}
type KnowledgeCitation struct {
	ID               string `json:"id"`
	Revision         int64  `json:"revision"`
	DocumentID       string `json:"document_id"`
	DocumentRevision int64  `json:"document_revision"`
}
type SkillCitation struct {
	ID        string              `json:"id"`
	Name      string              `json:"name"`
	Revision  int64               `json:"revision"`
	Knowledge []KnowledgeCitation `json:"knowledge"`
}
type TaskSnapshot struct {
	Skills        []SkillCitation      `json:"skills"`
	MessageSource *TaskMessageSource   `json:"message_source,omitempty"`
	Agent         RuntimeConfiguration `json:"agent"`
	Documents     []ArticleResponse    `json:"documents"`
	Assets        []AssetResponse      `json:"assets"`
}
type TaskOperation struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	TargetID   string    `json:"target_id"`
	TargetKind string    `json:"target_kind"`
	Action     string    `json:"action"`
	Result     string    `json:"result"`
	Revision   int64     `json:"revision"`
	Version    int64     `json:"version"`
	Generation int64     `json:"generation"`
	CreatedAt  time.Time `json:"created_at"`
}
type TaskImportRequest struct {
	ArtifactID string `json:"artifact_id" binding:"required,max=200"`
}
type TaskArtifact struct {
	ImportedAssetID string    `json:"imported_asset_id,omitempty"`
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	Arguments       string    `json:"arguments"`
	CreatedAt       time.Time `json:"created_at"`
}
type TaskRunResponse struct {
	ID         string          `json:"id"`
	TaskID     string          `json:"task_id"`
	Status     string          `json:"status"`
	Number     int64           `json:"number"`
	CreatedAt  time.Time       `json:"created_at"`
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt time.Time       `json:"finished_at"`
	Output     string          `json:"output,omitempty"`
	Failure    string          `json:"failure,omitempty"`
	Snapshot   *TaskSnapshot   `json:"snapshot,omitempty"`
	Operations []TaskOperation `json:"operations,omitempty"`
	Artifacts  []TaskArtifact  `json:"artifacts,omitempty"`
}
type ScheduleTiming struct {
	Kind    string    `json:"kind"`
	Clock   string    `json:"clock"`
	At      time.Time `json:"at"`
	Weekday int       `json:"weekday"`
}
type ScheduleRequest struct {
	Task   TaskRequest    `json:"task"`
	Timing ScheduleTiming `json:"timing"`
}
type ScheduleResponse struct {
	ID          string         `json:"id"`
	TaskID      string         `json:"task_id"`
	InitiatorID string         `json:"initiator_id"`
	AgentID     string         `json:"agent_id"`
	Title       string         `json:"title"`
	Status      string         `json:"status"`
	Version     int64          `json:"version"`
	Timing      ScheduleTiming `json:"timing"`
	NextAt      time.Time      `json:"next_at"`
	CreatedAt   time.Time      `json:"created_at"`
}
type ScheduleMutationRequest struct {
	Action          string `json:"action" binding:"required,oneof=pause resume"`
	ExpectedVersion int64  `json:"expected_version" binding:"required,gt=0"`
}
type ScheduleTriggerResponse struct {
	RunID       string    `json:"run_id"`
	Outcome     string    `json:"outcome"`
	Reason      string    `json:"reason"`
	ScheduledAt time.Time `json:"scheduled_at"`
	ProcessedAt time.Time `json:"processed_at"`
}
