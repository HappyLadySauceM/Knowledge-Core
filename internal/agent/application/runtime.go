package application

import (
	"context"
	"errors"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/agent/domain"
	"reflect"
	"slices"
)

func runtimeSnapshot(actor string, a domain.Agent, c domain.Connection) contracts.RuntimeSnapshot {
	av, cv := a.Snapshot(), c.Snapshot()
	return contracts.RuntimeSnapshot{OrganizationID: av.OrganizationID, InitiatorID: actor, AgentID: av.ID, AgentVersion: av.Version, ConnectionID: cv.ID, ConnectionVersion: cv.Version, Name: av.Name, Prompt: av.Prompt, Model: av.Model, SkillIDs: av.SkillIDs}
}
func (s *Service) CaptureRuntime(ctx context.Context, r contracts.RuntimeRequest) (out contracts.RuntimeSnapshot, err error) {
	defer func() {
		if errors.Is(err, ErrForbidden) {
			err = contracts.ErrForbidden
		}
	}()
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, r.InitiatorID, r.OrganizationID, false); e != nil {
			return ErrForbidden
		}
		// Lock configuration in the same connection-before-Agent order as configuration writes.
		// 与配置写入保持连接先于 Agent 的锁顺序；预读仅定位，锁后必须重查。
		pre, e := tx.Store.InspectAgent(ctx, r.OrganizationID, r.AgentID)
		if e != nil {
			return e
		}
		c, e := tx.Store.Connection(ctx, r.OrganizationID, pre.Snapshot().ConnectionID)
		if e != nil {
			return e
		}
		a, e := tx.Store.Agent(ctx, r.OrganizationID, r.AgentID)
		if e != nil {
			return e
		}
		av := a.Snapshot()
		if av.ConnectionID != c.Snapshot().ID {
			return ErrConflict
		}
		if !av.Enabled {
			return ErrForbidden
		}
		if !c.HasModel(av.Model) {
			return ErrInvalid
		}
		out = runtimeSnapshot(r.InitiatorID, a, c)
		return nil
	})
	if err != nil {
		out = contracts.RuntimeSnapshot{}
	}
	return
}
func (s *Service) CheckRuntime(ctx context.Context, snapshot contracts.RuntimeSnapshot) (err error) {
	defer func() {
		if errors.Is(err, ErrForbidden) {
			err = contracts.ErrForbidden
		}
	}()
	return s.work.Within(ctx, func(tx Transaction) error {
		if e := member(ctx, tx, snapshot.InitiatorID, snapshot.OrganizationID, false); e != nil {
			return ErrForbidden
		}
		current, e := tx.Store.Agent(ctx, snapshot.OrganizationID, snapshot.AgentID)
		if e != nil {
			return e
		}
		if !current.Snapshot().Enabled {
			return ErrForbidden
		}
		disabled, e := tx.Store.DisabledSince(ctx, snapshot.OrganizationID, snapshot.AgentID, snapshot.AgentVersion)
		if e != nil {
			return e
		}
		if disabled {
			return ErrForbidden
		}
		a, e := tx.Store.AgentVersion(ctx, snapshot.OrganizationID, snapshot.AgentID, snapshot.AgentVersion)
		if e != nil {
			return e
		}
		c, e := tx.Store.ConnectionVersion(ctx, snapshot.OrganizationID, snapshot.ConnectionID, snapshot.ConnectionVersion)
		if e != nil {
			return e
		}
		for _, id := range snapshot.SkillIDs {
			if !slices.Contains(current.Snapshot().SkillIDs, id) {
				return ErrForbidden
			}
		}
		if !reflect.DeepEqual(snapshot, runtimeSnapshot(snapshot.InitiatorID, a, c)) || !a.Snapshot().Enabled || !c.HasModel(snapshot.Model) {
			return ErrForbidden
		}
		return nil
	})
}
