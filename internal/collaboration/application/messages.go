package application

import (
	"context"
	"errors"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"sort"
	"time"
)

func resources(ctx context.Context, tx Transaction, org, actor, body string, refs []Reference) (groups, assets []string, err error) {
	if len(refs) > 10 {
		return nil, nil, ErrInvalid
	}
	gs := map[string]bool{}
	as := map[string]bool{}
	seen := map[string]bool{}
	for _, id := range media.IDs(body) {
		as[id] = true
	}
	for _, r := range refs {
		if seen[r.Kind+":"+r.ID] {
			return nil, nil, ErrInvalid
		}
		seen[r.Kind+":"+r.ID] = true
		switch r.Kind {
		case "document":
			if r.Revision < 1 || tx.Documents == nil {
				return nil, nil, ErrInvalid
			}
			d, e := tx.Documents.ReadDocument(ctx, content.DocumentRequest{ActorID: actor, OrganizationID: org, ID: r.ID, Revision: r.Revision})
			if e != nil {
				return nil, nil, ErrNotFound
			}
			for _, id := range d.SourceGroups {
				gs[id] = true
			}
			for _, id := range media.IDs(d.Body) {
				as[id] = true
			}
		case "file":
			if r.Revision != 0 {
				return nil, nil, ErrInvalid
			}
			as[r.ID] = true
		default:
			return nil, nil, ErrInvalid
		}
	}
	if len(as) > 256 {
		return nil, nil, ErrInvalid
	}
	for id := range as {
		if tx.Assets == nil {
			return nil, nil, ErrInvalid
		}
		a, e := tx.Assets.ReadAsset(ctx, media.AssetRequest{ActorID: actor, OrganizationID: org, ID: id})
		if e != nil {
			return nil, nil, ErrNotFound
		}
		for _, g := range a.SourceGroups {
			gs[g] = true
		}
		assets = append(assets, id)
	}
	if len(gs) > 16 {
		return nil, nil, ErrInvalid
	}
	for id := range gs {
		g, e := tx.Store.Group(ctx, org, id, false)
		if e != nil || !g.CanRead(actor) {
			return nil, nil, ErrNotFound
		}
		groups = append(groups, id)
	}
	sort.Strings(groups)
	sort.Strings(assets)
	return
}
func messageView(v domain.MessageState) MessageView {
	return MessageView{ID: v.ID, GroupID: v.GroupID, AuthorID: v.AuthorID, AuthorKind: v.AuthorKind, Body: v.Body, ReplyToID: v.ReplyToID, RunID: v.RunID, Sequence: v.Sequence, CreatedAt: v.CreatedAt, References: referenceViews(v.References), Mentions: participantViews(v.Mentions), SourceGroups: v.SourceGroups}
}

func (s *Service) Send(ctx context.Context, c MessageCommand) (out MessageView, err error) {
	if len(c.Body) > 8000 || len(c.References) > 10 || len(c.Mentions) > 20 || len(c.ClientKey) > 128 {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, c.OrganizationID, c.ActorID); e != nil {
			return e
		}
		agentIDs := []string{}
		for _, p := range c.Mentions {
			if p.Kind == "agent" {
				agentIDs = append(agentIDs, p.ID)
			}
		}
		sort.Strings(agentIDs)
		if len(agentIDs) > 0 {
			if tx.Queue == nil {
				return ErrUnavailable
			}
			if e := tx.Queue.LockReplies(ctx); e != nil {
				return e
			}
			for _, id := range agentIDs {
				if _, e := tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: id}); e != nil {
					return ErrInvalid
				}
			}
		}
		if e := tx.Store.LockAccess(ctx, c.OrganizationID, false); e != nil {
			return e
		}
		g, e := tx.Store.Group(ctx, c.OrganizationID, c.GroupID, false)
		if e != nil || !g.CanRead(c.ActorID) {
			return ErrNotFound
		}
		// A retried send with the same client key returns the already committed message
		// instead of spending another sequence or enqueueing duplicate replies.
		// 相同客户端幂等键的重试返回已提交的消息，不再消耗序列或重复入队回复。
		if c.ClientKey != "" {
			existing, ke := tx.Store.MessageByKey(ctx, c.OrganizationID, c.GroupID, c.ActorID, c.ClientKey)
			if ke == nil {
				out = messageView(existing.Snapshot())
				out.ReplyRunIDs, ke = tx.Store.ReplyRuns(ctx, c.OrganizationID, c.GroupID, existing.Snapshot().ID)
				return ke
			}
			if !errors.Is(ke, ErrNotFound) {
				return ke
			}
		}
		groups, assets, e := resources(ctx, tx, c.OrganizationID, c.ActorID, c.Body, c.References)
		if e != nil {
			return e
		}
		if c.ReplyToID != "" {
			parent, e := tx.Store.Message(ctx, c.OrganizationID, c.GroupID, c.ReplyToID)
			if e != nil {
				return e
			}
			pv := parent.Snapshot()
			for _, id := range pv.SourceGroups {
				sg, e := tx.Store.Group(ctx, c.OrganizationID, id, false)
				if e != nil || !sg.CanRead(c.ActorID) {
					return ErrNotFound
				}
			}
			if _, _, e = resources(ctx, tx, c.OrganizationID, c.ActorID, pv.Body, referenceViews(pv.References)); e != nil {
				return e
			}
			groups = append(groups, pv.SourceGroups...)
		}
		uniqueGroups := map[string]bool{c.GroupID: true}
		for _, id := range groups {
			uniqueGroups[id] = true
		}
		if len(uniqueGroups) > 16 {
			return ErrInvalid
		}
		groups = nil
		for id := range uniqueGroups {
			groups = append(groups, id)
		}
		sort.Strings(groups)
		id, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		seq, e := tx.Store.NextSequence(ctx, c.OrganizationID, c.GroupID)
		if e != nil {
			return e
		}
		refs := make([]domain.ReferenceState, 0, len(c.References))
		for _, r := range c.References {
			refs = append(refs, domain.ReferenceState{Kind: r.Kind, ID: r.ID, Revision: r.Revision})
		}
		m, e := domain.NewHumanMessage(g, domain.MessageState{ID: id, OrganizationID: c.OrganizationID, GroupID: c.GroupID, AuthorID: c.ActorID, Body: c.Body, ReplyToID: c.ReplyToID, Sequence: seq, CreatedAt: time.Now().UTC().Truncate(time.Microsecond), References: refs, Mentions: domainParticipants(c.Mentions), SourceGroups: groups})
		if e != nil {
			return e
		}
		if e = tx.Store.InsertMessage(ctx, m, c.ClientKey); e != nil {
			return e
		}
		if len(assets) > 0 {
			if tx.References == nil {
				return ErrInvalid
			}
			if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Kind: "group", ConsumerID: c.GroupID, Slot: "message:" + id, AssetIDs: assets}); e != nil {
				return e
			}
		}
		if e = tx.Audit.Record(ctx, AuditRecord{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Action: "collaboration.message.sent", TargetID: id}); e != nil {
			return e
		}
		out = messageView(m.Snapshot())
		for _, agentID := range agentIDs {
			runID, e := tx.Queue.EnqueueReply(ctx, execution.ReplyRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: agentID, GroupID: c.GroupID, MessageID: id})
			if e != nil {
				return e
			}
			out.ReplyRunIDs = append(out.ReplyRunIDs, runID)
		}
		return nil
	})
	if err != nil {
		out = MessageView{}
	}
	return
}
