package contracts

import "context"

type ReplyOrigin struct{ OrganizationID, InitiatorID, AgentID, GroupID, MessageID string }
type ReplyReference struct {
	Kind, ID string
	Revision int64
}
type ReplyContext struct {
	Origin                   ReplyOrigin
	MessageIDs, SourceGroups []string
	References               []ReplyReference
	Body                     string
}

// Replies supplies a fixed, read-only conversation context and a fenced caller-owned commit.
// Replies 提供固定只读会话上下文；提交必须由持有 fence 的调用方在共享事务内执行。
type Replies interface {
	CaptureReply(context.Context, ReplyOrigin) (ReplyContext, error)
	CheckReply(context.Context, ReplyContext, string) error
	CheckReplyControl(context.Context, ReplyContext, string) error
	LinkReply(context.Context, ReplyOrigin, string) error
	CommitReply(context.Context, ReplyContext, string, string) (string, error)
}
