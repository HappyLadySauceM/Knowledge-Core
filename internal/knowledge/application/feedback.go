package application

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

func feedbackView(f domain.Feedback) FeedbackView {
	v := f.Snapshot()
	return FeedbackView{ID: v.ID, ActorID: v.ActorID, Reason: v.Reason, CandidateID: v.CandidateID, Revision: v.Revision, Helpful: v.Helpful, CreatedAt: v.CreatedAt.UnixMicro()}
}

type boundWork struct{ tx Transaction }

func (w boundWork) Within(ctx context.Context, fn func(Transaction) error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	return fn(w.tx)
}
func (s *Service) Feedback(ctx context.Context, c FeedbackCommand) (out FeedbackView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true); e != nil {
			return e
		}
		entry, sources, _, e := entryAccess(ctx, tx, c.OrganizationID, c.ActorID, c.ID)
		if e != nil {
			return e
		}
		v := entry.Snapshot()
		if v.Status != "active" {
			return ErrForbidden
		}
		if c.Revision != v.Revision {
			return ErrConflict
		}
		d, e := tx.Store.Domain(ctx, c.OrganizationID, v.DomainID)
		if e != nil {
			return e
		}
		if d.Snapshot().Archived {
			return ErrForbidden
		}
		existing, e := tx.Store.Feedback(ctx, c.OrganizationID, c.ID, c.Revision, c.ActorID, c.Helpful)
		if e == nil {
			out = feedbackView(existing)
			return nil
		}
		if !errors.Is(e, ErrNotFound) {
			return e
		}
		id, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		state := domain.FeedbackState{ID: id, OrganizationID: c.OrganizationID, ActorID: c.ActorID, EntryID: c.ID, Revision: c.Revision, Helpful: c.Helpful, Reason: c.Reason, CreatedAt: time.Now()}
		if _, e = domain.NewFeedback(state); e != nil {
			return e
		}
		if !c.Helpful {
			latest, e := tx.Store.Version(ctx, c.OrganizationID, c.ID, c.Revision)
			if e != nil {
				return e
			}
			body := contentView(latest.Snapshot().Content)
			body.Conclusion = c.Reason
			candidate, e := New(boundWork{tx}).CreateCandidate(ctx, CandidateCommand{OrganizationID: c.OrganizationID, ActorID: c.ActorID, DomainID: v.DomainID, KnowledgeID: c.ID, SkillID: c.SkillID, Change: "correction", Reason: "用户反馈：需要纠正，尚未替换正式知识。", Content: body, Sources: sources})
			if e != nil {
				return e
			}
			state.CandidateID = candidate.ID
		}
		f, e := domain.NewFeedback(state)
		if e != nil {
			return e
		}
		if e = tx.Store.InsertFeedback(ctx, f); e != nil {
			return e
		}
		out = feedbackView(f)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.feedback.created", c.ID})
	})
	if err != nil {
		return FeedbackView{}, err
	}
	return
}
func (s *Service) Feedbacks(ctx context.Context, q Query) (out []FeedbackView, err error) {
	out = []FeedbackView{}
	if e := page(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		if _, _, _, e := entryAccess(ctx, tx, q.OrganizationID, q.ActorID, q.ID); e != nil {
			return e
		}
		values, e := tx.Store.Feedbacks(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			out = append(out, feedbackView(v))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
