package application

import (
	"context"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"sort"
)

func sameParticipants(a, b []domain.Participant) bool {
	if len(a) != len(b) {
		return false
	}
	seen := map[domain.Participant]bool{}
	for _, p := range a {
		seen[p] = true
	}
	for _, p := range b {
		if !seen[p] {
			return false
		}
		delete(seen, p)
	}
	return len(seen) == 0
}
func (s *Service) SaveGroup(ctx context.Context, c GroupCommand) (out GroupView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := member(ctx, tx, c.OrganizationID, c.ActorID)
		if e != nil {
			return e
		}
		var old domain.Group
		if c.ID != "" {
			old, e = tx.Store.Group(ctx, c.OrganizationID, c.ID, false)
			if e != nil {
				return e
			}
			if !old.CanRead(c.ActorID) {
				return ErrNotFound
			}
			if old.Snapshot().Version != c.ExpectedVersion {
				return ErrConflict
			}
		} else if c.ExpectedVersion != 0 {
			return ErrInvalid
		}
		// Validate external participants before taking the authorization barrier, keeping configuration locks ordered.
		// 在取得授权屏障前验证外部参与者，保持配置锁的顺序。
		validation := append([]Participant(nil), c.Participants...)
		sort.Slice(validation, func(i, j int) bool { return validation[i].ID < validation[j].ID })
		for _, p := range validation {
			switch p.Kind {
			case "human":
				if _, e = member(ctx, tx, c.OrganizationID, p.ID); e != nil {
					return ErrInvalid
				}
			case "agent":
				if c.ID != "" && old.HasAgent(p.ID) {
					continue
				}
				if tx.Agents == nil {
					return ErrInvalid
				}
				if _, e = tx.Agents.CaptureRuntime(ctx, agent.RuntimeRequest{OrganizationID: c.OrganizationID, InitiatorID: c.ActorID, AgentID: p.ID}); e != nil {
					return ErrInvalid
				}
			default:
				return ErrInvalid
			}
		}
		if e = tx.Store.LockAccess(ctx, c.OrganizationID, true); e != nil {
			return e
		}
		action := "collaboration.group.updated"
		var g domain.Group
		if c.ID == "" {
			n, e := tx.Store.GroupCount(ctx, c.OrganizationID)
			if e != nil {
				return e
			}
			if n >= 1000 {
				return ErrInvalid
			}
			id, e := cryptoutil.NewID()
			if e != nil {
				return e
			}
			g, e = domain.NewGroup(domain.GroupState{ID: id, OrganizationID: c.OrganizationID, OwnerID: c.ActorID, Name: c.Name, Avatar: c.Avatar, Announcement: c.Announcement, Participants: domainParticipants(c.Participants)})
			if e != nil {
				return e
			}
			if e = tx.Store.InsertGroup(ctx, g); e != nil {
				return e
			}
			action = "collaboration.group.created"
		} else {
			g, e = tx.Store.Group(ctx, c.OrganizationID, c.ID, true)
			if e != nil {
				return e
			}
			if e = g.ChangeMetadata(c.ActorID, role == "owner" || role == "admin", c.ExpectedVersion, c.Name, c.Avatar, c.Announcement); e != nil {
				return e
			}
			if !sameParticipants(old.Snapshot().Participants, domainParticipants(c.Participants)) {
				if e = g.ReplaceParticipants(c.ActorID, g.Snapshot().Version, domainParticipants(c.Participants)); e != nil {
					return e
				}
			}
			if e = tx.Store.SaveGroup(ctx, g, c.ExpectedVersion); e != nil {
				return e
			}
		}
		if e = tx.Audit.Record(ctx, AuditRecord{OrganizationID: c.OrganizationID, ActorID: c.ActorID, Action: action, TargetID: g.Snapshot().ID}); e != nil {
			return e
		}
		out, e = groupView(ctx, tx, g.Snapshot().ID, c.OrganizationID, c.ActorID)
		return e
	})
	if err != nil {
		out = GroupView{}
	}
	return
}
func (s *Service) TransferOwnership(ctx context.Context, q Query, expected int64, next string) (out GroupView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if _, e := member(ctx, tx, q.OrganizationID, q.ActorID); e != nil {
			return e
		}
		if _, e := member(ctx, tx, q.OrganizationID, next); e != nil {
			return ErrInvalid
		}
		if e := tx.Store.LockAccess(ctx, q.OrganizationID, true); e != nil {
			return e
		}
		g, e := tx.Store.Group(ctx, q.OrganizationID, q.GroupID, true)
		if e != nil {
			return e
		}
		if e = g.TransferOwnership(q.ActorID, expected, next); e != nil {
			return e
		}
		if e = tx.Store.SaveGroup(ctx, g, expected); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, AuditRecord{OrganizationID: q.OrganizationID, ActorID: q.ActorID, Action: "collaboration.group.transferred", TargetID: q.GroupID}); e != nil {
			return e
		}
		out, e = groupView(ctx, tx, q.GroupID, q.OrganizationID, q.ActorID)
		return e
	})
	if err != nil {
		out = GroupView{}
	}
	return
}
