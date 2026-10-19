package contracts

import "context"

type RuntimeRequest struct{ OrganizationID, InitiatorID, AgentID string }

// RuntimeSnapshot contains fixed non-secret configuration and the original human authority.
// RuntimeSnapshot 保存固定非秘密配置及原始人类授权身份。
type RuntimeSnapshot struct {
	OrganizationID, InitiatorID, AgentID, ConnectionID, Name, Prompt, Model string
	AgentVersion, ConnectionVersion                                         int64
	SkillIDs                                                                []string
}
type RuntimeReader interface {
	CaptureRuntime(context.Context, RuntimeRequest) (RuntimeSnapshot, error)
	CheckRuntime(context.Context, RuntimeSnapshot) error
}
type ToolDefinition struct{ Name, Description, Parameters string }
type ToolExecutor interface {
	Invoke(ctx context.Context, name, operationID, arguments string) (string, error)
}
type CheckPointStore interface {
	Get(context.Context, string) ([]byte, bool, error)
	Set(context.Context, string, []byte) error
}
type RuntimeGuard interface{ Check(context.Context) error }
type RuntimeInput struct {
	Guard                       RuntimeGuard
	Snapshot                    RuntimeSnapshot
	RunID, Instruction, Context string
	Tools                       []ToolDefinition
	Executor                    ToolExecutor
	CheckPoints                 CheckPointStore
}
type RuntimeEngine interface {
	Execute(context.Context, RuntimeInput) (string, error)
}
