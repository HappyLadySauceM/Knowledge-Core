package application

import (
	"context"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	collaboration "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/contracts"
)

type ExtractionConfigurationView struct {
	AgentID, UpdatedBy string
	Version            int64
}
type ExtractionConfigurationCommand struct {
	OrganizationID, ActorID, AgentID string
	ExpectedVersion                  int64
}
type QuietWindowView struct {
	GroupID, AuthorizerID string
	Enabled               bool
	Version               int64
}
type QuietWindowCommand struct {
	OrganizationID, ActorID, GroupID string
	Enabled                          bool
	ExpectedVersion                  int64
}

func (s *Service) ExtractionConfiguration(ctx context.Context, q Query) (out ExtractionConfigurationView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		c, e := tx.Store.ExtractionConfiguration(ctx, q.OrganizationID)
		if e != nil {
			return e
		}
		v := c.Snapshot()
		out = ExtractionConfigurationView{AgentID: v.AgentID, UpdatedBy: v.UpdatedBy, Version: v.Version}
		return nil
	})
	if err != nil {
		return ExtractionConfigurationView{}, err
	}
	return
}
func (s *Service) ConfigureExtraction(ctx context.Context, c ExtractionConfigurationCommand) (out ExtractionConfigurationView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		membership, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: c.OrganizationID, UserID: c.ActorID})
		if e != nil || membership.Role != "owner" {
			return ErrForbidden
		}
		// Validate the independent Agent before taking source/catalog locks, matching queue admission order.
		// 独立 Agent 在来源/目录锁之前验证，保持与队列准入一致的锁序。
		if c.AgentID != "" {
			if tx.Agents == nil {
				return ErrUnavailable
			}
			if _, e = tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: c.AgentID}); e != nil {
				return ErrForbidden
			}
		}
		if _, e = begin(ctx, tx, c.OrganizationID, c.ActorID, true); e != nil {
			return e
		}
		v, e := tx.Store.ExtractionConfiguration(ctx, c.OrganizationID)
		if e != nil {
			return e
		}
		if e = v.Configure(c.ExpectedVersion, c.AgentID, c.ActorID); e != nil {
			return e
		}
		if e = tx.Store.SaveExtractionConfiguration(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		a := v.Snapshot()
		out = ExtractionConfigurationView{AgentID: a.AgentID, UpdatedBy: a.UpdatedBy, Version: a.Version}
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.extraction.configured", c.AgentID})
	})
	if err != nil {
		return ExtractionConfigurationView{}, err
	}
	return
}
func (s *Service) QuietWindow(ctx context.Context, q Query) (out QuietWindowView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := begin(ctx, tx, q.OrganizationID, q.ActorID, false); e != nil {
			return e
		}
		if tx.Windows == nil {
			return ErrUnavailable
		}
		if _, e := tx.Windows.CaptureWindow(ctx, collaboration.WindowRequest{OrganizationID: q.OrganizationID, ActorID: q.ActorID, GroupID: q.ID, HeadOnly: true}); e != nil {
			return ErrForbidden
		}
		v, e := tx.Store.QuietWindow(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		a := v.Snapshot()
		out = QuietWindowView{GroupID: a.GroupID, AuthorizerID: a.AuthorizerID, Enabled: a.Enabled, Version: a.Version}
		return nil
	})
	if err != nil {
		return QuietWindowView{}, err
	}
	return
}
func (s *Service) ConfigureQuietWindow(ctx context.Context, c QuietWindowCommand) (out QuietWindowView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		var pinnedAgent string
		var pinnedConfig int64
		if c.Enabled {
			if _, e := tx.Memberships.Membership(ctx, organization.MembershipRequest{OrganizationID: c.OrganizationID, UserID: c.ActorID}); e != nil {
				return ErrForbidden
			}
			cfg, e := tx.Store.ExtractionConfiguration(ctx, c.OrganizationID)
			if e != nil {
				return e
			}
			pinnedAgent = cfg.Snapshot().AgentID
			pinnedConfig = cfg.Snapshot().Version
			if pinnedAgent == "" || tx.Agents == nil {
				return ErrUnavailable
			}
			if _, e = tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: pinnedAgent}); e != nil {
				return ErrForbidden
			}
		}
		if _, e := begin(ctx, tx, c.OrganizationID, c.ActorID, true); e != nil {
			return e
		}
		if tx.Windows == nil {
			return ErrUnavailable
		}
		w, e := tx.Windows.CaptureWindow(ctx, collaboration.WindowRequest{OrganizationID: c.OrganizationID, ActorID: c.ActorID, GroupID: c.GroupID, HeadOnly: true})
		if e != nil || w.OwnerID != c.ActorID {
			return ErrForbidden
		}
		v, e := tx.Store.QuietWindow(ctx, c.OrganizationID, c.GroupID)
		if e != nil {
			return e
		}
		if c.Enabled {
			config, e := tx.Store.ExtractionConfiguration(ctx, c.OrganizationID)
			if e != nil {
				return e
			}
			if config.Snapshot().AgentID != pinnedAgent || config.Snapshot().Version != pinnedConfig {
				return ErrConflict
			}
		}
		if e = v.Configure(c.ExpectedVersion, c.Enabled, c.ActorID); e != nil {
			return e
		}
		if e = tx.Store.SaveQuietWindow(ctx, v, c.ExpectedVersion); e != nil {
			return e
		}
		a := v.Snapshot()
		out = QuietWindowView{GroupID: a.GroupID, AuthorizerID: a.AuthorizerID, Enabled: a.Enabled, Version: a.Version}
		return tx.Audit.Record(ctx, AuditRecord{c.OrganizationID, c.ActorID, "knowledge.quiet.configured", c.GroupID})
	})
	if err != nil {
		return QuietWindowView{}, err
	}
	return
}
