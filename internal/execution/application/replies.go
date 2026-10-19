package application

import (
	"context"
	"encoding/json"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"sort"
	"time"
)

func captureReply(ctx context.Context, tx Transaction, t domain.Task, snapshot Snapshot) (Snapshot, error) {
	v := t.Snapshot()
	if tx.Replies == nil {
		return Snapshot{}, ErrInvalid
	}
	r, e := tx.Replies.CaptureReply(ctx, collaboration.ReplyOrigin{OrganizationID: v.OrganizationID, InitiatorID: v.InitiatorID, AgentID: v.AgentID, GroupID: v.Delegation.Targets[0], MessageID: v.Delegation.Targets[1]})
	if e != nil {
		return Snapshot{}, ErrForbidden
	}
	if snapshot.Skills != nil {
		for _, id := range snapshot.Skills.AssetIDs {
			a, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{OrganizationID: v.OrganizationID, ActorID: v.InitiatorID, ID: id})
			if e != nil {
				return Snapshot{}, ErrForbidden
			}
			snapshot.Assets = append(snapshot.Assets, a)
		}
		r.SourceGroups = unique(append(r.SourceGroups, snapshot.Skills.SourceGroups...))
		sort.Strings(r.SourceGroups)
		for _, id := range snapshot.Skills.AssetIDs {
			found := false
			for _, ref := range r.References {
				if ref.Kind == "file" && ref.ID == id {
					found = true
				}
			}
			if !found {
				r.References = append(r.References, collaboration.ReplyReference{Kind: "file", ID: id})
			}
		}
		if len(r.References) > 30 {
			return Snapshot{}, ErrInvalid
		}
	}
	snapshot.Reply = &r
	if _, e = snapshotSources(snapshot); e != nil {
		return Snapshot{}, e
	}
	b, e := json.Marshal(snapshot)
	if e != nil || len(b) > 700<<10 {
		return Snapshot{}, ErrInvalid
	}
	return snapshot, nil
}

// EnqueueReply is an internal transaction-bound command; HTTP cannot select this delegation.
// EnqueueReply 是内部事务绑定命令；HTTP 不能自行选择该委托。
func EnqueueReply(ctx context.Context, tx Transaction, c contracts.ReplyRequest, capacity int64) (string, error) {
	if capacity < 1 || capacity > 1000 {
		return "", ErrInvalid
	}
	now := time.Now()
	id, e := cryptoutil.NewID()
	if e != nil {
		return "", e
	}
	t, e := domain.NewTask(domain.TaskState{ID: id, OrganizationID: c.OrganizationID, InitiatorID: c.InitiatorID, AgentID: c.AgentID, Title: "群聊 Agent 回复", Instruction: "仅回答固定上下文中的原始人类消息。不改变文档、文件、权限或其他业务，不调用工具。", CreatedAt: now, Delegation: domain.DelegationState{Kind: "reply", Action: "reply", Targets: []string{c.GroupID, c.MessageID}}})
	if e != nil {
		return "", e
	}
	if e = tx.Store.LockQueue(ctx); e != nil {
		return "", e
	}
	if e = tx.Store.InsertTask(ctx, t, false); e != nil {
		return "", e
	}
	s := Service{limits: Limits{Capacity: capacity}, now: time.Now}
	r, e := s.admit(ctx, tx, t, now)
	if e != nil {
		return "", e
	}
	runID := r.Run.Snapshot().ID
	if e = tx.Audit.Record(ctx, c.OrganizationID, c.InitiatorID, "execution.reply.queued", runID); e != nil {
		return "", e
	}
	return runID, nil
}
