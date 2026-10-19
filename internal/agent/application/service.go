package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	org "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Service struct {
	work   UnitOfWork
	keys   Credentials
	models ModelGateway
	policy EndpointPolicy
}

func New(work UnitOfWork, keys Credentials, models ModelGateway, policy EndpointPolicy) *Service {
	return &Service{work, keys, models, policy}
}
func member(ctx context.Context, tx Transaction, actor, organization string, manage bool) error {
	if actor == "" || organization == "" {
		return ErrForbidden
	}
	m, e := tx.Memberships.Membership(ctx, org.MembershipRequest{UserID: actor, OrganizationID: organization})
	if e != nil {
		return e
	}
	if m.Role != "owner" && m.Role != "admin" && (manage || m.Role != "member") {
		return ErrForbidden
	}
	return nil
}
func page(q *Query) error {
	if q.Offset < 0 || q.Limit < 0 || q.Limit > 100 {
		return ErrInvalid
	}
	if q.Limit == 0 {
		q.Limit = 50
	}
	return nil
}
func connectionView(c domain.Connection) ConnectionView {
	s := c.Snapshot()
	return ConnectionView{s.ID, s.Name, s.Protocol, s.BaseURL, s.Models, s.EncryptedKey != "", s.Version}
}
func agentView(a domain.Agent) AgentView {
	s := a.Snapshot()
	return AgentView{s.ID, s.Name, s.Duty, s.Prompt, s.ConnectionID, s.Model, s.Enabled, s.Version, s.SkillIDs}
}
func (s *Service) Connections(ctx context.Context, q Query) (out []ConnectionView, err error) {
	out = []ConnectionView{}
	if err = page(&q); err != nil {
		return
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, q.ActorID, q.OrganizationID, true); e != nil {
			return e
		}
		rows, e := tx.Store.Connections(ctx, q.OrganizationID, q.Offset, q.Limit)
		if e != nil {
			return e
		}
		for _, v := range rows {
			out = append(out, connectionView(v))
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return
}
func (s *Service) Agents(ctx context.Context, q Query) (out []AgentView, err error) {
	out = []AgentView{}
	if err = page(&q); err != nil {
		return
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, q.ActorID, q.OrganizationID, false); e != nil {
			return e
		}
		rows, e := tx.Store.Agents(ctx, q.OrganizationID, q.Offset, q.Limit)
		if e != nil {
			return e
		}
		for _, v := range rows {
			view := agentView(v)
			if len(view.SkillIDs) > 0 {
				if tx.Skills == nil {
					view.SkillIDs = nil
				} else {
					view.SkillIDs, e = tx.Skills.VisibleSkills(ctx, knowledge.SkillRequest{OrganizationID: q.OrganizationID, ActorID: q.ActorID, IDs: view.SkillIDs})
					if e != nil {
						return e
					}
				}
			}
			out = append(out, view)
		}
		return nil
	})
	if err != nil {
		out = nil
	}
	return
}
func (s *Service) SaveConnection(ctx context.Context, c ConnectionCommand) (out ConnectionView, err error) {
	if c.ExpectedVersion < 0 {
		return out, ErrInvalid
	}
	creating := c.ID == ""
	if creating {
		if c.ExpectedVersion != 0 {
			return out, ErrInvalid
		}
		c.ID, err = cryptoutil.NewID()
		if err != nil {
			return
		}
	} else if c.ExpectedVersion < 1 {
		return out, ErrInvalid
	}
	if s.policy == nil {
		return out, ErrUnavailable
	}
	if err = s.policy.Validate(c.BaseURL); err != nil {
		return
	}
	if len(c.APIKey) > 8192 || !utf8.ValidString(c.APIKey) || strings.ContainsFunc(c.APIKey, unicode.IsControl) {
		return out, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, c.ActorID, c.OrganizationID, true); e != nil {
			return e
		}
		var encrypted string
		if !creating {
			old, e := tx.Store.Connection(ctx, c.OrganizationID, c.ID)
			if e != nil {
				return e
			}
			previous := old.Snapshot()
			if previous.Version != c.ExpectedVersion {
				return ErrConflict
			}
			encrypted = previous.EncryptedKey
		}
		if c.APIKey != "" {
			if s.keys == nil {
				return ErrUnavailable
			}
			var e error
			encrypted, e = s.keys.Seal(c.OrganizationID, c.ID, c.APIKey)
			if e != nil {
				return e
			}
		}
		value, e := domain.NewConnection(domain.ConnectionState{ID: c.ID, OrganizationID: c.OrganizationID, Name: strings.TrimSpace(c.Name), Protocol: c.Protocol, BaseURL: strings.TrimRight(c.BaseURL, "/"), EncryptedKey: encrypted, Models: c.Models, Version: c.ExpectedVersion + 1})
		if e != nil {
			return e
		}
		models, e := tx.Store.ConnectionModelsInUse(ctx, c.OrganizationID, c.ID)
		if e != nil {
			return e
		}
		for _, id := range models {
			if !value.HasModel(id) {
				return ErrReferenced
			}
		}
		if e = tx.Store.SaveConnection(ctx, value, c.ExpectedVersion); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "agent.connection.saved", c.ID); e != nil {
			return e
		}
		out = connectionView(value)
		return nil
	})
	if err != nil {
		out = ConnectionView{}
	}
	return
}
func (s *Service) RemoveConnection(ctx context.Context, c ConnectionCommand) error {
	if c.ID == "" || c.ExpectedVersion < 1 {
		return ErrInvalid
	}
	return s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, c.ActorID, c.OrganizationID, true); e != nil {
			return e
		}
		if _, e := tx.Store.Connection(ctx, c.OrganizationID, c.ID); e != nil {
			return e
		}
		used, e := tx.Store.ConnectionModelsInUse(ctx, c.OrganizationID, c.ID)
		if e != nil {
			return e
		}
		if len(used) > 0 {
			return ErrReferenced
		}
		if e = tx.Store.RemoveConnection(ctx, c.OrganizationID, c.ID, c.ExpectedVersion); e != nil {
			return e
		}
		return tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "agent.connection.deleted", c.ID)
	})
}
func (s *Service) SaveAgent(ctx context.Context, c AgentCommand) (out AgentView, err error) {
	creating := c.ID == ""
	if c.ExpectedVersion < 0 || (creating && c.ExpectedVersion != 0) || (!creating && c.ExpectedVersion < 1) {
		return out, ErrInvalid
	}
	if creating {
		c.ID, err = cryptoutil.NewID()
		if err != nil {
			return
		}
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, c.ActorID, c.OrganizationID, true); e != nil {
			return e
		}
		conn, e := tx.Store.Connection(ctx, c.OrganizationID, c.ConnectionID)
		if e != nil {
			return e
		}
		if !conn.HasModel(c.Model) {
			return ErrInvalid
		}
		if len(c.SkillIDs) > 0 {
			if tx.Skills == nil {
				return ErrUnavailable
			}
			if _, e = tx.Skills.CaptureSkills(ctx, knowledge.SkillRequest{OrganizationID: c.OrganizationID, ActorID: c.ActorID, IDs: c.SkillIDs}); e != nil {
				return ErrForbidden
			}
		}
		value, e := domain.NewAgent(domain.AgentState{ID: c.ID, OrganizationID: c.OrganizationID, Name: strings.TrimSpace(c.Name), Duty: c.Duty, Prompt: c.Prompt, ConnectionID: c.ConnectionID, Model: c.Model, Enabled: c.Enabled, Version: c.ExpectedVersion + 1, SkillIDs: c.SkillIDs})
		if e != nil {
			return e
		}
		if e = tx.Store.SaveAgent(ctx, value, c.ExpectedVersion); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "agent.configuration.saved", c.ID); e != nil {
			return e
		}
		out = agentView(value)
		return nil
	})
	if err != nil {
		out = AgentView{}
	}
	return
}
func (s *Service) Probe(ctx context.Context, c ConnectionCommand, model string) (string, error) {
	var snapshot domain.Connection
	var key string
	e := s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, c.ActorID, c.OrganizationID, true); e != nil {
			return e
		}
		v, e := tx.Store.Connection(ctx, c.OrganizationID, c.ID)
		if e != nil {
			return e
		}
		if !v.HasModel(model) {
			return ErrInvalid
		}
		snapshot = v
		return nil
	})
	if e != nil {
		return "", e
	}
	encrypted := snapshot.Snapshot().EncryptedKey
	if encrypted != "" {
		if s.keys == nil {
			return "", ErrUnavailable
		}
		key, e = s.keys.Open(c.OrganizationID, c.ID, encrypted)
		if e != nil {
			return "", e
		}
	}
	if s.models == nil {
		return "", ErrUnavailable
	}
	return s.models.Probe(ctx, snapshot, model, key)
}
