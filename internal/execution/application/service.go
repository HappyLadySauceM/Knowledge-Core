package application

import (
	"context"
	"encoding/json"
	"errors"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

type Service struct {
	work   UnitOfWork
	engine agent.RuntimeEngine
	stager media.Stager
	limits Limits
	now    func() time.Time
}

func New(work UnitOfWork, engine agent.RuntimeEngine, stager media.Stager, limits Limits) (*Service, error) {
	if work == nil || engine == nil || stager == nil || limits.Concurrency < 1 || limits.Concurrency > 16 || limits.Capacity < limits.Concurrency || limits.Capacity > 1000 || limits.Lease < 3*time.Second || limits.Lease > time.Minute || limits.Timeout < time.Second || limits.Timeout > 30*time.Minute {
		return nil, ErrInvalid
	}
	return &Service{work: work, engine: engine, stager: stager, limits: limits, now: time.Now}, nil
}
func member(ctx context.Context, tx Transaction, actor, organization string) (string, error) {
	if actor == "" || organization == "" {
		return "", ErrInvalid
	}
	v, e := tx.Memberships.Membership(ctx, org.MembershipRequest{UserID: actor, OrganizationID: organization})
	if e != nil {
		return "", ErrForbidden
	}
	return v.Role, nil
}
func delegation(d domain.DelegationState) Delegation {
	return Delegation{Kind: d.Kind, Action: d.Action, Mode: d.Mode, Targets: append([]string(nil), d.Targets...), DocumentReferences: append([]string(nil), d.DocumentReferences...), AssetReferences: append([]string(nil), d.AssetReferences...), ReplacementAssetID: d.ReplacementAssetID, AllowPublicReplacement: d.AllowPublicReplacement}
}
func taskView(t domain.Task) TaskView {
	v := t.Snapshot()
	return TaskView{ID: v.ID, OrganizationID: v.OrganizationID, InitiatorID: v.InitiatorID, AgentID: v.AgentID, Title: v.Title, Instruction: v.Instruction, Source: MessageSource{GroupID: v.SourceGroupID, MessageID: v.SourceMessageID}, Delegation: delegation(v.Delegation), CreatedAt: v.CreatedAt}
}
func runView(r RunRecord) RunView {
	v := r.Run.Snapshot()
	return RunView{ID: v.ID, TaskID: v.TaskID, Status: v.Status, Number: v.Number, Fence: v.Fence, Output: v.Output, Failure: v.Failure, CreatedAt: v.CreatedAt, StartedAt: v.StartedAt, FinishedAt: v.FinishedAt, Snapshot: r.Snapshot}
}
func newTask(c TaskCommand, now time.Time) (domain.Task, error) {
	id, e := cryptoutil.NewID()
	if e != nil {
		return domain.Task{}, e
	}
	d := c.Delegation
	return domain.NewTask(domain.TaskState{SourceGroupID: c.Source.GroupID, SourceMessageID: c.Source.MessageID, ID: id, OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: c.AgentID, Title: c.Title, Instruction: c.Instruction, CreatedAt: now.UTC(), Delegation: domain.DelegationState{Kind: d.Kind, Action: d.Action, Mode: d.Mode, Targets: d.Targets, DocumentReferences: d.DocumentReferences, AssetReferences: d.AssetReferences, ReplacementAssetID: d.ReplacementAssetID, AllowPublicReplacement: d.AllowPublicReplacement}})
}
func contains(ids []string, id string) bool {
	for _, v := range ids {
		if id == v {
			return true
		}
	}
	return false
}
func capture(ctx context.Context, tx Transaction, t domain.Task) (snapshot Snapshot, err error) {
	v := t.Snapshot()
	role, e := member(ctx, tx, v.InitiatorID, v.OrganizationID)
	if e != nil {
		return snapshot, e
	}
	snapshot.Runtime, e = tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: v.OrganizationID, InitiatorID: v.InitiatorID, AgentID: v.AgentID})
	if e != nil {
		return snapshot, e
	}
	if len(snapshot.Runtime.SkillIDs) > 0 {
		if tx.Skills == nil {
			return snapshot, ErrForbidden
		}
		k, e := tx.Skills.CaptureSkills(ctx, knowledge.SkillRequest{OrganizationID: v.OrganizationID, ActorID: v.InitiatorID, IDs: snapshot.Runtime.SkillIDs})
		if e != nil {
			return snapshot, ErrForbidden
		}
		snapshot.Skills = &k
	}
	if v.Delegation.Kind == "reply" {
		return captureReply(ctx, tx, t, snapshot)
	}
	if v.Delegation.Kind == "extraction" {
		return captureExtraction(ctx, tx, t, snapshot)
	}
	if v.SourceGroupID != "" {
		if tx.MessageSources == nil {
			return snapshot, ErrInvalid
		}
		m, e := tx.MessageSources.CaptureMessageSource(ctx, collaboration.MessageSourceOrigin{OrganizationID: v.OrganizationID, GroupID: v.SourceGroupID, MessageID: v.SourceMessageID}, v.InitiatorID)
		if e != nil {
			return snapshot, ErrForbidden
		}
		snapshot.Message = &m
	}
	docIDs := append([]string(nil), v.Delegation.DocumentReferences...)
	assetIDs := append([]string(nil), v.Delegation.AssetReferences...)
	if snapshot.Skills != nil {
		assetIDs = append(assetIDs, snapshot.Skills.AssetIDs...)
	}
	if v.Delegation.Kind == "document" {
		docIDs = append(docIDs, v.Delegation.Targets...)
	} else {
		assetIDs = append(assetIDs, v.Delegation.Targets...)
	}
	if v.Delegation.ReplacementAssetID != "" {
		assetIDs = append(assetIDs, v.Delegation.ReplacementAssetID)
	}
	seen := map[string]bool{}
	for _, id := range docIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		action := "read"
		if v.Delegation.Kind == "document" && contains(v.Delegation.Targets, id) {
			action = v.Delegation.Action
			if action == "edit" && v.Delegation.Mode != "edit" {
				action = v.Delegation.Mode
			}
		}
		doc, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, ID: id, Action: action})
		if e != nil {
			return Snapshot{}, e
		}
		snapshot.Documents = append(snapshot.Documents, doc)
		assetIDs = append(assetIDs, media.IDs(doc.Body)...)
	}
	seen = map[string]bool{}
	for _, id := range assetIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		file, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, ID: id})
		if e != nil {
			return Snapshot{}, e
		}
		if v.Delegation.Kind == "attachment" && contains(v.Delegation.Targets, id) {
			if role == "member" && file.OwnerID != v.InitiatorID {
				return Snapshot{}, ErrForbidden
			}
			if v.Delegation.Action == "replace" && file.Visibility == "public" && !v.Delegation.AllowPublicReplacement {
				return Snapshot{}, ErrInvalid
			}
		}
		snapshot.Assets = append(snapshot.Assets, file)
	}
	if len(snapshot.Assets) > 256 {
		return Snapshot{}, ErrInvalid
	}
	if _, e := snapshotSources(snapshot); e != nil {
		return Snapshot{}, e
	}
	data, e := json.Marshal(snapshot)
	if e != nil {
		return Snapshot{}, e
	}
	if len(data) > 700<<10 {
		return Snapshot{}, ErrInvalid
	}
	return snapshot, nil
}
func validate(ctx context.Context, tx Transaction, snapshot Snapshot, actor string) error {
	v := snapshot.Runtime
	if snapshot.Extraction != nil {
		if tx.Extractions == nil {
			return ErrForbidden
		}
		if e := tx.Extractions.CheckExtraction(ctx, *snapshot.Extraction, actor); e != nil {
			return ErrForbidden
		}
	}
	if snapshot.Skills != nil {
		if tx.Skills == nil {
			return ErrForbidden
		}
		k := *snapshot.Skills
		k.ActorID = actor
		if e := tx.Skills.CheckSkills(ctx, k); e != nil {
			return ErrForbidden
		}
	} else if len(v.SkillIDs) > 0 {
		return ErrForbidden
	}
	if snapshot.Reply != nil {
		if tx.Replies == nil {
			return ErrInvalid
		}
		if e := tx.Replies.CheckReply(ctx, *snapshot.Reply, actor); e != nil {
			return ErrForbidden
		}
	}
	if _, e := member(ctx, tx, actor, v.OrganizationID); e != nil {
		return e
	}
	if snapshot.Message != nil {
		if tx.MessageSources == nil {
			return ErrForbidden
		}
		if e := tx.MessageSources.CheckMessageSource(ctx, *snapshot.Message, actor); e != nil {
			return ErrForbidden
		}
	}
	groups, e := snapshotSources(snapshot)
	if e != nil {
		return e
	}
	allowed := map[string]bool{}
	for _, id := range groups {
		allowed[id] = true
	}
	for _, doc := range snapshot.Documents {
		current, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{ActorID: actor, OrganizationID: v.OrganizationID, ID: doc.ID})
		if e != nil {
			return e
		}
		for _, id := range current.SourceGroups {
			if !allowed[id] {
				return ErrForbidden
			}
		}
	}
	for _, file := range snapshot.Assets {
		current, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: actor, OrganizationID: v.OrganizationID, ID: file.ID})
		if e != nil {
			return e
		}
		for _, id := range current.SourceGroups {
			if !allowed[id] {
				return ErrForbidden
			}
		}
	}
	return nil
}
func checkRuntime(ctx context.Context, tx Transaction, snapshot Snapshot) error {
	if e := tx.Agents.CheckRuntime(ctx, snapshot.Runtime); e != nil {
		return e
	}
	return validate(ctx, tx, snapshot, snapshot.Runtime.InitiatorID)
}
func (s *Service) admit(ctx context.Context, tx Transaction, t domain.Task, now time.Time) (RunRecord, error) {
	active, queued, e := tx.Store.Counts(ctx)
	if e != nil {
		return RunRecord{}, e
	}
	if active+queued >= s.limits.Capacity {
		return RunRecord{}, ErrCapacity
	}
	snapshot, e := capture(ctx, tx, t)
	if e != nil {
		return RunRecord{}, e
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return RunRecord{}, e
	}
	number, e := tx.Store.NextRunNumber(ctx, t.Snapshot().ID)
	if e != nil {
		return RunRecord{}, e
	}
	r, e := domain.NewRun(id, t, number, now)
	if e != nil {
		return RunRecord{}, e
	}
	if e = tx.Store.InsertRun(ctx, r, snapshot); e != nil {
		return RunRecord{}, e
	}
	ids := []string{}
	if snapshot.Message != nil {
		ids = append(ids, snapshot.Message.AssetIDs...)
	}
	if snapshot.Extraction != nil {
		ids = append(ids, snapshot.Extraction.AssetIDs...)
	}
	for _, file := range snapshot.Assets {
		ids = append(ids, file.ID)
	}
	v := t.Snapshot()
	if snapshot.Skills != nil {
		ids = append(ids, snapshot.Skills.AssetIDs...)
	}
	if e = tx.AssetReferences.Replace(ctx, media.ReferenceSet{ActorID: v.InitiatorID, OrganizationID: v.OrganizationID, Kind: "execution", ConsumerID: id, Slot: "context", AssetIDs: ids}); e != nil {
		return RunRecord{}, e
	}
	if snapshot.Extraction != nil {
		if e = tx.Extractions.LinkExtraction(ctx, *snapshot.Extraction, id); e != nil {
			return RunRecord{}, e
		}
	}
	if snapshot.Reply != nil {
		if e = tx.Replies.LinkReply(ctx, snapshot.Reply.Origin, id); e != nil {
			return RunRecord{}, e
		}
	}
	return RunRecord{Run: r, Snapshot: snapshot}, nil
}
func (s *Service) Create(ctx context.Context, c TaskCommand) (out TaskView, err error) {
	if c.Delegation.Kind != "document" && c.Delegation.Kind != "attachment" {
		return out, ErrInvalid
	}
	t, e := newTask(c, s.now())
	if e != nil {
		return out, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		if _, e := member(ctx, tx, c.ActorID, c.OrganizationID); e != nil {
			return e
		}
		if e := tx.Store.InsertTask(ctx, t, false); e != nil {
			return e
		}
		r, e := s.admit(ctx, tx, t, s.now())
		if e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "execution.task.create", t.Snapshot().ID); e != nil {
			return e
		}
		out = taskView(t)
		rv := runView(r)
		out.Latest = &rv
		return nil
	})
	if err != nil {
		return TaskView{}, err
	}
	return
}
func taskAccess(ctx context.Context, tx Transaction, q Query) (domain.Task, error) {
	role, e := member(ctx, tx, q.ActorID, q.OrganizationID)
	if e != nil {
		return domain.Task{}, e
	}
	t, e := tx.Store.Task(ctx, q.OrganizationID, q.ID)
	if e != nil {
		return t, e
	}
	if t.Snapshot().Delegation.Kind != "reply" && t.Snapshot().InitiatorID != q.ActorID && role == "member" {
		return domain.Task{}, ErrNotFound
	}
	return t, nil
}
func (s *Service) Get(ctx context.Context, q Query) (out TaskView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		t, e := taskAccess(ctx, tx, q)
		if e != nil {
			return e
		}
		r, e := tx.Store.Latest(ctx, q.OrganizationID, q.ID)
		if errors.Is(e, ErrNotFound) {
			if e = taskResources(ctx, tx, t, q.ActorID); e != nil {
				return e
			}
			out = taskView(t)
			return nil
		}
		if e != nil {
			return e
		}
		if e = validateRun(ctx, tx, r, q.ActorID); e != nil {
			return e
		}
		ops, e := tx.Store.Operations(ctx, r.Run.Snapshot().ID)
		if e != nil {
			return e
		}
		out = taskView(t)
		rv := runView(r)
		rv.Operations = ops
		rv.Artifacts, e = tx.Store.Artifacts(ctx, rv.ID)
		if e != nil {
			return e
		}
		out.Latest = &rv
		return nil
	})
	if err != nil {
		return TaskView{}, err
	}
	return
}
func paging(q *Query) error {
	if q.Limit == 0 {
		q.Limit = 50
	}
	if q.Limit < 1 || q.Limit > 100 || q.Offset < 0 || len(q.Search) > 200 {
		return ErrInvalid
	}
	switch q.Status {
	case "", "queued", "running", "succeeded", "failed", "cancelled", "conflicted", "blocked":
		return nil
	}
	return ErrInvalid
}
func (s *Service) List(ctx context.Context, q Query) (out []TaskView, err error) {
	if e := paging(&q); e != nil {
		return nil, e
	}
	out = []TaskView{}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := member(ctx, tx, q.ActorID, q.OrganizationID)
		if e != nil {
			return e
		}
		q.IncludeAll = role != "member"
		rows, e := tx.Store.Tasks(ctx, q)
		if e != nil {
			return e
		}
		for _, t := range rows {
			r, e := tx.Store.Latest(ctx, q.OrganizationID, t.Snapshot().ID)
			if e != nil {
				return e
			}
			if e = validateRun(ctx, tx, r, q.ActorID); e != nil {
				continue
			}
			v := taskView(t)
			rv := runView(r)
			v.Latest = &rv
			out = append(out, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) Runs(ctx context.Context, q Query) (out []RunView, err error) {
	if e := paging(&q); e != nil {
		return nil, e
	}
	out = []RunView{}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := taskAccess(ctx, tx, q); e != nil {
			return e
		}
		rows, e := tx.Store.Runs(ctx, q.OrganizationID, q.ID, q.Offset, q.Limit)
		if e != nil {
			return e
		}
		for _, r := range rows {
			if e = validateRun(ctx, tx, r, q.ActorID); e != nil {
				continue
			}
			v := runView(r)
			v.Snapshot = Snapshot{}
			v.Output = ""
			out = append(out, v)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) Retry(ctx context.Context, q Query) (out RunView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		t, e := taskAccess(ctx, tx, q)
		if e != nil {
			return e
		}
		previous, e := tx.Store.Latest(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		if previous.Snapshot.Extraction != nil {
			return ErrInvalid
		}
		if previous.Snapshot.Reply != nil {
			if tx.Replies == nil {
				return ErrForbidden
			}
			if e = tx.Replies.CheckReplyControl(ctx, *previous.Snapshot.Reply, q.ActorID); e != nil {
				return ErrForbidden
			}
		}
		if !previous.Run.Terminal() {
			return ErrConflict
		}
		if e = validateRun(ctx, tx, previous, q.ActorID); e != nil {
			return e
		}
		r, e := s.admit(ctx, tx, t, s.now())
		if e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, q.OrganizationID, q.ActorID, "execution.run.retry", r.Run.Snapshot().ID); e != nil {
			return e
		}
		out = runView(r)
		return nil
	})
	if err != nil {
		return RunView{}, err
	}
	return
}
func (s *Service) Cancel(ctx context.Context, q Query) (out RunView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		record, e := tx.Store.Run(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		rq := q
		rq.ID = record.Run.Snapshot().TaskID
		if _, e = taskAccess(ctx, tx, rq); e != nil {
			return e
		}
		if e = validateRun(ctx, tx, record, q.ActorID); e != nil {
			return e
		}
		if record.Snapshot.Reply != nil {
			if tx.Replies == nil {
				return ErrForbidden
			}
			if e = tx.Replies.CheckReplyControl(ctx, *record.Snapshot.Reply, q.ActorID); e != nil {
				return ErrForbidden
			}
		}
		if record.Snapshot.Extraction != nil && record.Snapshot.Runtime.InitiatorID != q.ActorID {
			return ErrForbidden
		}
		fence := record.Run.Snapshot().Fence
		if e = record.Run.Cancel(s.now()); e != nil {
			return e
		}
		if e = tx.Store.SaveRun(ctx, record.Run, fence); e != nil {
			return e
		}
		if _, e = extractionTerminal(ctx, tx, record, "cancelled", "cancelled by the original human", ""); e != nil {
			return e
		}
		if e = tx.AssetReferences.Remove(ctx, q.OrganizationID, "execution", q.ID); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, q.OrganizationID, q.ActorID, "execution.run.cancel", q.ID); e != nil {
			return e
		}
		out = runView(record)
		out.Operations, e = tx.Store.Operations(ctx, q.ID)
		if e != nil {
			return e
		}
		out.Artifacts, e = tx.Store.Artifacts(ctx, q.ID)
		return e
	})
	if err != nil {
		return RunView{}, err
	}
	return
}
func safeFailure(e error) (status, reason string) {
	switch {
	case errors.Is(e, ErrConflict), errors.Is(e, content.ErrConflict), errors.Is(e, media.ErrConflict):
		return "conflicted", "target or configuration version changed; inspect committed operations"
	case errors.Is(e, ErrForbidden), errors.Is(e, content.ErrForbidden), errors.Is(e, content.ErrNotFound), errors.Is(e, media.ErrForbidden), errors.Is(e, media.ErrNotFound), errors.Is(e, agent.ErrForbidden):
		return "blocked", "original authority or source access is no longer valid"
	case errors.Is(e, context.DeadlineExceeded):
		return "failed", "execution time budget exceeded"
	case errors.Is(e, context.Canceled):
		return "failed", "worker stopped; inspect committed operations before retry"
	default:
		return "failed", "execution failed; inspect saved output and committed operations"
	}
}
