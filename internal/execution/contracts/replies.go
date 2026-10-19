package contracts

import "context"

type ReplyRequest struct{ OrganizationID, InitiatorID, AgentID, GroupID, MessageID string }

// ReplyQueue shares task admission limits; implementations bind to the caller's SQL transaction.
// ReplyQueue 与任务共享准入额度；实现绑定调用方 SQL 事务。
type ReplyQueue interface {
	LockReplies(context.Context) error
	EnqueueReply(context.Context, ReplyRequest) (string, error)
}
