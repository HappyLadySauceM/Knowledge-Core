package application

import (
	"context"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"slices"
	"sort"
)

func begin(ctx context.Context, tx Transaction, org, actor string, write bool) (string, error) {
	if org == "" || actor == "" {
		return "", ErrForbidden
	}
	m, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: org, UserID: actor})
	if e != nil {
		return "", ErrForbidden
	}
	if _, e = tx.Sources.ReadableGroups(ctx, org, actor); e != nil {
		return "", ErrForbidden
	}
	if e = tx.Store.LockCatalog(ctx, org, write); e != nil {
		return "", e
	}
	return m.Role, nil
}
func (s *Service) SaveDomain(ctx context.Context, c DomainCommand) (out DomainView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true)
		if e != nil {
			return e
		}
		ids := slices.Clone(c.Maintainers)
		slices.Sort(ids)
		for _, id := range ids {
			if _, e = tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: c.OrganizationID, UserID: id}); e != nil {
				return ErrInvalid
			}
		}
		state := domain.DomainState{ID: c.ID, OrganizationID: c.OrganizationID, Name: c.Name, Description: c.Description, Aliases: c.Aliases, Maintainers: c.Maintainers, Archived: c.Archived, Policy: c.Policy}
		var d domain.Domain
		if c.ID == "" {
			if c.ExpectedVersion != 0 {
				return ErrInvalid
			}
			if role != "owner" && role != "admin" {
				return ErrForbidden
			}
			state.ID, e = cryptoutil.NewID()
			if e != nil {
				return e
			}
			d, e = domain.NewDomain(state)
		} else {
			d, e = tx.Store.Domain(ctx, c.OrganizationID, c.ID)
			if e != nil {
				return e
			}
			if !d.CanMaintain(c.ActorID, role) {
				return ErrForbidden
			}
			e = d.Change(c.ExpectedVersion, state)
		}
		if e != nil {
			return e
		}
		if e = tx.Store.SaveDomain(ctx, d, c.ExpectedVersion); e != nil {
			return e
		}
		out = domainView(d)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.domain.saved", out.ID})
	})
	if err != nil {
		return DomainView{}, err
	}
	return
}
func (s *Service) Domains(ctx context.Context, q Query) (out []DomainView, err error) {
	out = []DomainView{}
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 || len(q.Search) > 200 {
		return nil, ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		values, e := tx.Store.Domains(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			out = append(out, domainView(v))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func checkSources(ctx context.Context, tx Transaction, org, actor string, values []Source) (groups, assets []string, err error) {
	if len(values) == 0 || len(values) > 16 {
		return nil, nil, ErrInvalid
	}
	gs, as := map[string]bool{}, map[string]bool{}
	count := 0
	for _, s := range values {
		docs := map[Reference]bool{}
		files := map[string]bool{}
		for _, id := range s.MessageIDs {
			count++
			if count > 50 {
				return nil, nil, ErrInvalid
			}
			v, e := tx.Messages.CaptureMessageSource(ctx, collaboration.MessageSourceOrigin{OrganizationID: org, GroupID: s.GroupID, MessageID: id}, actor)
			if e != nil {
				return nil, nil, ErrForbidden
			}
			for _, g := range v.SourceGroups {
				gs[g] = true
			}
			for _, a := range v.AssetIDs {
				as[a] = true
				files[a] = true
			}
			for _, d := range v.DocumentReferences {
				docs[Reference{Kind: "document", ID: d.ID, Revision: d.Revision}] = true
			}
		}
		for _, r := range s.References {
			if r.Kind == "document" && !docs[r] || r.Kind == "file" && !files[r.ID] {
				return nil, nil, ErrInvalid
			}
		}
	}
	if len(gs) > 16 || len(as) > 256 {
		return nil, nil, ErrInvalid
	}
	for g := range gs {
		groups = append(groups, g)
	}
	for a := range as {
		assets = append(assets, a)
	}
	sort.Strings(groups)
	sort.Strings(assets)
	return
}
func bases(ctx context.Context, tx Transaction, org, actor, domainID, knowledgeID, skillID string) (b domain.BaseState, doc content.Document, err error) {
	if domainID == "" {
		if knowledgeID != "" || skillID != "" {
			err = ErrInvalid
		}
		return
	}
	d, e := tx.Store.Domain(ctx, org, domainID)
	if e != nil {
		err = e
		return
	}
	b.Domain = d.Snapshot().Version
	if knowledgeID != "" {
		entry, _, _, e := entryAccess(ctx, tx, org, actor, knowledgeID)
		if e != nil {
			err = e
			return
		}
		v := entry.Snapshot()
		if v.DomainID != domainID || v.Status != "active" {
			err = ErrForbidden
			return
		}
		doc, e = tx.Documents.ReadDocument(ctx, content.DocumentRequest{OrganizationID: org, ActorID: actor, ID: v.DocumentID})
		if e != nil {
			err = ErrForbidden
			return
		}
		b.KnowledgeID = v.ID
		b.Knowledge = v.Revision
		b.Document = doc.Revision
	}
	if skillID != "" {
		skill, _, e := skillAccess(ctx, tx, org, actor, skillID)
		if e != nil {
			err = e
			return
		}
		v := skill.Snapshot()
		if v.DomainID != domainID || v.Status != "active" {
			err = ErrForbidden
			return
		}
		groups, e := tx.Store.SourceGroups(ctx, org, "skill", skillID)
		if e != nil {
			err = e
			return
		}
		if e = tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: org, ActorID: actor, GroupIDs: groups}); e != nil {
			err = ErrForbidden
			return
		}
		b.SkillID = v.ID
		b.Skill = v.Revision
	}
	return
}
func (s *Service) CreateCandidate(ctx context.Context, c CandidateCommand) (out CandidateView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true); e != nil {
			return e
		}
		groups, assets, e := checkSources(ctx, tx, c.OrganizationID, c.ActorID, c.Sources)
		if e != nil {
			return e
		}
		b, _, e := bases(ctx, tx, c.OrganizationID, c.ActorID, c.DomainID, c.KnowledgeID, c.SkillID)
		if e != nil {
			return e
		}
		id, e := cryptoutil.NewID()
		if e != nil {
			return e
		}
		candidate, e := domain.NewCandidate(domain.CandidateState{ID: id, OrganizationID: c.OrganizationID, DomainID: c.DomainID, InitiatorID: c.ActorID, Change: c.Change, Reason: c.Reason, SkillInstruction: c.SkillInstruction, Content: contentState(c.Content), Sources: sourceStates(c.Sources), Base: b})
		if e != nil {
			return e
		}
		for _, asset := range media.IDs(domain.RenderContent(candidate.Snapshot().Content)) {
			if !slices.Contains(assets, asset) {
				return ErrInvalid
			}
		}
		if e = tx.Store.SaveCandidate(ctx, candidate, 0); e != nil {
			return e
		}
		if e = tx.Store.AppendSources(ctx, c.OrganizationID, "candidate", id, "candidate", c.Sources, groups); e != nil {
			return e
		}
		if e = tx.References.Replace(ctx, media.ReferenceSet{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Kind: "knowledge-candidate", ConsumerID: id, Slot: "sources", AssetIDs: assets}); e != nil {
			return e
		}
		out = candidateView(candidate)
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.candidate.created", id})
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
func candidateAccess(ctx context.Context, tx Transaction, q Query) (domain.Candidate, []string, error) {
	c, e := tx.Store.Candidate(ctx, q.OrganizationID, q.ID)
	if e != nil {
		return c, nil, e
	}
	v := c.Snapshot()
	groups, e := tx.Store.SourceGroups(ctx, q.OrganizationID, "candidate", q.ID)
	if e != nil {
		return c, nil, e
	}
	if e = tx.Sources.CheckGroups(ctx, collaboration.AccessRequest{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupIDs: groups}); e != nil {
		return c, nil, ErrNotFound
	}
	if _, _, e = checkSources(ctx, tx, q.OrganizationID, q.ActorID, sourceViews(v.Sources)); e != nil {
		return c, nil, ErrNotFound
	}
	return c, groups, nil
}
func (s *Service) Candidate(ctx context.Context, q Query) (out CandidateView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		c, _, e := candidateAccess(ctx, tx, q)
		if e == nil {
			out = candidateView(c)
		}
		return e
	})
	if err != nil {
		return CandidateView{}, err
	}
	return
}
func (s *Service) Candidates(ctx context.Context, q Query) (out []CandidateView, err error) {
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 || len(q.Search) > 200 {
		return nil, ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	out = []CandidateView{}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		var e error
		q.ReadableGroups, e = tx.Sources.ReadableGroups(ctx, q.OrganizationID, q.ActorID)
		if e != nil {
			return e
		}
		values, e := tx.Store.Candidates(ctx, q)
		if e != nil {
			return e
		}
		for _, v := range values {
			query := q
			query.ID = v.Snapshot().ID
			if c, _, e := candidateAccess(ctx, tx, query); e == nil {
				out = append(out, candidateView(c))
			} else if e != ErrNotFound {
				return e
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func render(c Content) string { return domain.RenderContent(contentState(c)) }
