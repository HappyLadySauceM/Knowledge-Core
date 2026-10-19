package application

import (
	"context"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"time"
)

func scheduleView(s domain.Schedule, t domain.Task) ScheduleView {
	v := s.Snapshot()
	return ScheduleView{Title: t.Snapshot().Title, AgentID: t.Snapshot().AgentID, ID: v.ID, TaskID: v.TaskID, InitiatorID: v.InitiatorID, Status: v.Status, Version: v.Version, Timing: Timing{Kind: v.Timing.Kind, Clock: v.Timing.Clock, At: v.Timing.At, Weekday: v.Timing.Weekday}, NextAt: v.NextAt, CreatedAt: v.CreatedAt}
}
func (s *Service) CreateSchedule(ctx context.Context, c ScheduleCommand) (out ScheduleView, err error) {
	if c.Task.Delegation.Kind != "document" && c.Task.Delegation.Kind != "attachment" {
		return out, ErrInvalid
	}
	now := s.now()
	t, e := newTask(c.Task, now)
	if e != nil {
		return out, e
	}
	id, e := cryptoutil.NewID()
	if e != nil {
		return out, e
	}
	schedule, e := domain.NewSchedule(id, t, domain.TimingState{Kind: c.Timing.Kind, Clock: c.Timing.Clock, At: c.Timing.At, Weekday: c.Timing.Weekday}, now)
	if e != nil {
		return out, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		if _, e := capture(ctx, tx, t); e != nil {
			return e
		}
		if e := tx.Store.InsertTask(ctx, t, true); e != nil {
			return e
		}
		if e := tx.Store.InsertSchedule(ctx, schedule); e != nil {
			return e
		}
		if e := tx.Audit.Record(ctx, c.Task.OrganizationID, c.Task.ActorID, "execution.schedule.create", id); e != nil {
			return e
		}
		out = scheduleView(schedule, t)
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return
}
func (s *Service) Schedules(ctx context.Context, q Query) (out []ScheduleView, err error) {
	if e := paging(&q); e != nil {
		return nil, e
	}
	out = []ScheduleView{}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := member(ctx, tx, q.ActorID, q.OrganizationID)
		if e != nil {
			return e
		}
		q.IncludeAll = role != "member"
		rows, e := tx.Store.Schedules(ctx, q)
		if e != nil {
			return e
		}
		for _, row := range rows {
			v := row.Snapshot()
			t, e := tx.Store.Task(ctx, q.OrganizationID, v.TaskID)
			if e != nil {
				return e
			}
			if e = taskResources(ctx, tx, t, q.ActorID); e != nil {
				continue
			}
			out = append(out, scheduleView(row, t))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return
}
func (s *Service) UpdateSchedule(ctx context.Context, c ScheduleMutation) (out ScheduleView, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		schedule, e := tx.Store.Schedule(ctx, c.OrganizationID, c.ID)
		if e != nil {
			return e
		}
		v := schedule.Snapshot()
		t, e := taskAccess(ctx, tx, Query{ActorID: c.ActorID, OrganizationID: c.OrganizationID, ID: v.TaskID})
		if e != nil {
			return e
		}
		if e = taskResources(ctx, tx, t, c.ActorID); e != nil {
			return e
		}
		switch c.Action {
		case "pause":
			e = schedule.Pause(c.ExpectedVersion)
		case "resume":
			t, te := tx.Store.Task(ctx, c.OrganizationID, v.TaskID)
			if te != nil {
				return te
			}
			if _, te = capture(ctx, tx, t); te != nil {
				return te
			}
			e = schedule.Resume(c.ExpectedVersion, s.now())
		default:
			return ErrInvalid
		}
		if e != nil {
			return e
		}
		if e = tx.Store.SaveSchedule(ctx, schedule, v.Version); e != nil {
			return e
		}
		if e = tx.Audit.Record(ctx, c.OrganizationID, c.ActorID, "execution.schedule."+c.Action, c.ID); e != nil {
			return e
		}
		out = scheduleView(schedule, t)
		return nil
	})
	if err != nil {
		return ScheduleView{}, err
	}
	return
}
func (s *Service) ScheduleTriggers(ctx context.Context, q Query) (out []Trigger, err error) {
	if e := paging(&q); e != nil {
		return nil, e
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		schedule, e := tx.Store.Schedule(ctx, q.OrganizationID, q.ID)
		if e != nil {
			return e
		}
		t, e := taskAccess(ctx, tx, Query{ActorID: q.ActorID, OrganizationID: q.OrganizationID, ID: schedule.Snapshot().TaskID})
		if e != nil {
			return e
		}
		if e = taskResources(ctx, tx, t, q.ActorID); e != nil {
			return e
		}
		out, e = tx.Store.Triggers(ctx, q.ID, q.Offset, q.Limit)
		return e
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Trigger{}
	}
	return
}

// Tick records one due point and advances directly beyond now, never replaying missed intervals.
// Tick 记录一个到期点并直接推进到当前时间以后，不重放离线期间的时点。
func (s *Service) Tick(ctx context.Context) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		now := s.now()
		rows, e := tx.Store.DueSchedules(ctx, now, 20)
		if e != nil {
			return e
		}
		for _, schedule := range rows {
			v := schedule.Snapshot()
			t, e := tx.Store.Task(ctx, v.OrganizationID, v.TaskID)
			if e != nil {
				return e
			}
			trigger := Trigger{ScheduleID: v.ID, ScheduledAt: v.NextAt, ProcessedAt: now.UTC(), Outcome: "skipped"}
			latest, e := tx.Store.Latest(ctx, v.OrganizationID, v.TaskID)
			if e != nil && !errors.Is(e, ErrNotFound) {
				return e
			}
			if e == nil && !latest.Run.Terminal() {
				trigger.Reason = "previous run is still active"
			} else {
				active, queued, e := tx.Store.Counts(ctx)
				if e != nil {
					return e
				}
				switch {
				case active+queued >= s.limits.Capacity:
					trigger.Reason = "queue capacity exceeded"
				case now.Sub(v.NextAt) > time.Minute:
					trigger.Reason = "missed schedule time; no catch-up"
				default:
					if _, e = capture(ctx, tx, t); e != nil {
						trigger.Outcome = "blocked"
						trigger.Reason = "original authority, source or Agent is unavailable"
					} else {
						r, e := s.admit(ctx, tx, t, now)
						if e != nil {
							return e
						}
						trigger.RunID = r.Run.Snapshot().ID
						trigger.Outcome = "queued"
					}
				}
			}
			if e = schedule.Advance(v.Version, now); e != nil {
				return e
			}
			if e = tx.Store.SaveSchedule(ctx, schedule, v.Version); e != nil {
				return e
			}
			if e = tx.Store.InsertTrigger(ctx, trigger); e != nil {
				return e
			}
			if e = tx.Audit.Record(ctx, v.OrganizationID, v.InitiatorID, "execution.schedule.trigger", v.ID); e != nil {
				return e
			}
		}
		return nil
	})
}
