package application

import (
	"context"
	"encoding/json"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

func captureExtraction(ctx context.Context, tx Transaction, t domain.Task, snapshot Snapshot) (Snapshot, error) {
	v := t.Snapshot()
	if tx.Extractions == nil {
		return Snapshot{}, ErrInvalid
	}
	captured, e := tx.Extractions.CaptureExtraction(ctx, knowledge.ExtractionRequest{OrganizationID: v.OrganizationID, ExtractionID: v.Delegation.Targets[1], InitiatorID: v.InitiatorID, AgentID: v.AgentID, SkillIDs: snapshot.Runtime.SkillIDs})
	if e != nil {
		return Snapshot{}, e
	}
	if captured.GroupID != v.Delegation.Targets[0] {
		return Snapshot{}, ErrForbidden
	}
	snapshot.Extraction = &captured
	ids := append([]string(nil), captured.AssetIDs...)
	if snapshot.Skills != nil {
		ids = append(ids, snapshot.Skills.AssetIDs...)
	}
	for _, id := range unique(ids) {
		a, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{OrganizationID: v.OrganizationID, ActorID: v.InitiatorID, ID: id})
		if e != nil {
			return Snapshot{}, ErrForbidden
		}
		snapshot.Assets = append(snapshot.Assets, a)
	}
	if _, e = snapshotSources(snapshot); e != nil {
		return Snapshot{}, e
	}
	data, e := json.Marshal(snapshot)
	if e != nil || len(data) > 700<<10 {
		return Snapshot{}, ErrInvalid
	}
	return snapshot, nil
}

// EnqueueExtraction shares durable capacity and fencing with tasks and replies; it exposes no business tools.
// EnqueueExtraction 与任务及回复共享持久容量和 fence，不开放业务写工具。
func EnqueueExtraction(ctx context.Context, tx Transaction, c contracts.ExtractionRequest, capacity int64) (string, error) {
	if capacity < 1 || capacity > 1000 {
		return "", ErrInvalid
	}
	now := time.Now()
	id, e := cryptoutil.NewID()
	if e != nil {
		return "", e
	}
	if tx.Extractions == nil {
		return "", ErrInvalid
	}
	t, e := domain.NewTask(domain.TaskState{ID: id, OrganizationID: c.OrganizationID, InitiatorID: c.InitiatorID, AgentID: c.AgentID, Title: "群讨论知识提炼", Instruction: "只依据固定的人类消息及引用资料提炼知识，不执行工具、不改变权限。返回严格 JSON 对象 {\"candidates\":[{\"domain\":\"目录中的精确 ID、名称或别名，未知可空\",\"change\":\"new|supplement|correction|duplicate|conflict|unknown\",\"reason\":\"领域匹配及局限的说明\",\"content\":{\"conclusion\":\"结论\",\"evidence\":\"证据\",\"scope\":\"适用范围\",\"example\":\"例子\",\"questions\":[],\"fragments\":[]},\"message_ids\":[\"固定窗口内真实消息 ID\"]}]}；最多10项，无结论返回空数组。不要 Markdown 围栏，不得虚构证据或声称取得新权限。", CreatedAt: now, Delegation: domain.DelegationState{Kind: "extraction", Action: "extraction", Targets: []string{c.GroupID, c.ExtractionID}}})
	if e != nil {
		return "", e
	}
	if e = tx.Store.LockQueue(ctx); e != nil {
		return "", e
	}
	if e = tx.Store.InsertTask(ctx, t, false); e != nil {
		return "", e
	}
	service := Service{limits: Limits{Capacity: capacity}, now: time.Now}
	r, e := service.admit(ctx, tx, t, now)
	if e != nil {
		return "", e
	}
	run := r.Run.Snapshot().ID
	if e = tx.Audit.Record(ctx, c.OrganizationID, c.InitiatorID, "execution.extraction.queued", run); e != nil {
		return "", e
	}
	return run, nil
}
func extractionTerminal(ctx context.Context, tx Transaction, r RunRecord, status, reason, output string) (knowledge.ExtractionOutcome, error) {
	if r.Snapshot.Extraction == nil {
		return knowledge.ExtractionOutcome{Status: status, Reason: reason}, nil
	}
	if tx.Extractions == nil {
		return knowledge.ExtractionOutcome{}, ErrInvalid
	}
	return tx.Extractions.CompleteExtraction(ctx, *r.Snapshot.Extraction, r.Run.Snapshot().ID, status, reason, output)
}
