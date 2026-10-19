package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"slices"
)

func maintainCandidate(ctx context.Context, tx Transaction, org, actor, role string, c domain.Candidate) error {
	v := c.Snapshot()
	if v.DomainID == "" {
		if actor == v.InitiatorID || role == "owner" || role == "admin" {
			return nil
		}
		return ErrForbidden
	}
	d, e := tx.Store.Domain(ctx, org, v.DomainID)
	if e != nil {
		return e
	}
	if !d.CanMaintain(actor, role) {
		return ErrForbidden
	}
	return nil
}
func (s *Service) EditCandidate(ctx context.Context, r CandidateEditCommand) (out CandidateView, err error) {
	if r.Content == nil && r.SkillInstruction == nil {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, r.OrganizationID, r.ActorID, true)
		if e != nil {
			return e
		}
		c, _, e := candidateAccess(ctx, tx, Query{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: r.ID})
		if e != nil {
			return e
		}
		if e = maintainCandidate(ctx, tx, r.OrganizationID, r.ActorID, role, c); e != nil {
			return e
		}
		v := c.Snapshot()
		if r.Content != nil {
			_, assets, e := checkSources(ctx, tx, r.OrganizationID, r.ActorID, sourceViews(v.Sources))
			if e != nil {
				return e
			}
			for _, id := range media.IDs(render(*r.Content)) {
				if !slices.Contains(assets, id) {
					return ErrInvalid
				}
			}
			instruction := v.SkillInstruction
			if r.SkillInstruction != nil {
				instruction = *r.SkillInstruction
			}
			if e = c.Correct(r.ExpectedVersion, contentState(*r.Content), instruction); e != nil {
				return e
			}
		} else if e = c.CorrectSkill(r.ExpectedVersion, *r.SkillInstruction); e != nil {
			return e
		}
		if e = tx.Store.SaveCandidate(ctx, c, r.ExpectedVersion); e != nil {
			return e
		}
		out = candidateView(c)
		return tx.Audit.Record(ctx, AuditRecord{r.OrganizationID, r.ActorID, "knowledge.candidate.edited", r.ID})
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
func (s *Service) RecheckCandidate(ctx context.Context, r CandidateRecheckCommand) (out CandidateView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, r.OrganizationID, r.ActorID, true)
		if e != nil {
			return e
		}
		c, _, e := candidateAccess(ctx, tx, Query{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: r.ID})
		if e != nil {
			return e
		}
		if e = maintainCandidate(ctx, tx, r.OrganizationID, r.ActorID, role, c); e != nil {
			return e
		}
		d, e := tx.Store.Domain(ctx, r.OrganizationID, r.DomainID)
		if e != nil {
			return e
		}
		if d.Snapshot().Archived || !d.CanMaintain(r.ActorID, role) {
			return ErrForbidden
		}
		b, _, e := bases(ctx, tx, r.OrganizationID, r.ActorID, r.DomainID, r.KnowledgeID, r.SkillID)
		if e != nil {
			return e
		}
		if e = c.Recheck(r.ExpectedVersion, r.DomainID, b); e != nil {
			return e
		}
		if e = tx.Store.SaveCandidate(ctx, c, r.ExpectedVersion); e != nil {
			return e
		}
		out = candidateView(c)
		return tx.Audit.Record(ctx, AuditRecord{r.OrganizationID, r.ActorID, "knowledge.candidate.rechecked", r.ID})
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
func (s *Service) RejectCandidate(ctx context.Context, r CandidateRejectCommand) (out CandidateView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, r.OrganizationID, r.ActorID, true)
		if e != nil {
			return e
		}
		c, _, e := candidateAccess(ctx, tx, Query{OrganizationID: r.OrganizationID, ActorID: r.ActorID, ID: r.ID})
		if e != nil {
			return e
		}
		if c.Snapshot().InitiatorID != r.ActorID {
			if e = maintainCandidate(ctx, tx, r.OrganizationID, r.ActorID, role, c); e != nil {
				return e
			}
		}
		if e = c.Reject(r.ExpectedVersion, r.Reason); e != nil {
			return e
		}
		if e = tx.Store.SaveCandidate(ctx, c, r.ExpectedVersion); e != nil {
			return e
		}
		out = candidateView(c)
		return tx.Audit.Record(ctx, AuditRecord{r.OrganizationID, r.ActorID, "knowledge.candidate.rejected", r.ID})
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
