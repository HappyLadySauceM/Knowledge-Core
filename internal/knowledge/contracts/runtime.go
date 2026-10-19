package contracts

import "context"

type KnowledgePin struct {
	ID, DocumentID, Body       string
	Revision, DocumentRevision int64
}
type SkillPin struct {
	ID, Name, Instruction string
	Revision              int64
	Knowledge             []KnowledgePin
}

// SkillContext is fixed, non-authoritative input; it cannot grant tools or resource rights.
// SkillContext 是固定且不授予权限的输入，不能授予工具或资源权限。
type SkillContext struct {
	OrganizationID, ActorID string
	Skills                  []SkillPin
	SourceGroups, AssetIDs  []string
}
type SkillRequest struct {
	OrganizationID, ActorID string
	IDs                     []string
}
type RuntimeSkills interface {
	VisibleSkills(context.Context, SkillRequest) ([]string, error)
	CaptureSkills(context.Context, SkillRequest) (SkillContext, error)
	CheckSkills(context.Context, SkillContext) error
}
