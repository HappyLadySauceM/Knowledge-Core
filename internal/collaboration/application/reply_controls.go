package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
)

// CheckReplyControl never substitutes an administrator for the original human or group owner.
// CheckReplyControl 不允许管理员角色替代原始人类或群主的控制权限。
func CheckReplyControl(ctx context.Context, tx Transaction, c contracts.ReplyContext, actor string) error {
	if e := CheckReply(ctx, tx, c, actor); e != nil {
		return e
	}
	g, _, e := replyOrigin(ctx, tx, c.Origin, actor)
	if e != nil {
		return e
	}
	if actor != c.Origin.InitiatorID && actor != g.Snapshot().OwnerID {
		return ErrForbidden
	}
	return nil
}
func LinkReply(ctx context.Context, tx Transaction, r contracts.ReplyOrigin, id string) error {
	if _, _, e := replyOrigin(ctx, tx, r, r.InitiatorID); e != nil {
		return e
	}
	return tx.Store.LinkReply(ctx, r.OrganizationID, r.GroupID, r.MessageID, r.AgentID, id)
}
