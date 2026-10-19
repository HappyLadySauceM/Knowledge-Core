package domain

import (
	"strconv"
	"time"
	// Bundle timezone rules for minimal deployment images without system tzdata.
	// 内嵌时区规则，支持没有系统 tzdata 的最小部署镜像。
	_ "time/tzdata"
)

type TimingState struct {
	Kind, Clock string
	At          time.Time
	Weekday     int
}

func (t TimingState) Validate() error {
	switch t.Kind {
	case "once":
		if t.At.IsZero() || t.Clock != "" || t.Weekday != 0 {
			return ErrInvalid
		}
	case "daily", "weekly":
		if !t.At.IsZero() || len(t.Clock) != 5 || t.Clock[2] != ':' {
			return ErrInvalid
		}
		for _, i := range []int{0, 1, 3, 4} {
			if t.Clock[i] < '0' || t.Clock[i] > '9' {
				return ErrInvalid
			}
		}
		h, e := strconv.Atoi(t.Clock[:2])
		if e != nil || h < 0 || h > 23 {
			return ErrInvalid
		}
		m, e := strconv.Atoi(t.Clock[3:])
		if e != nil || m < 0 || m > 59 {
			return ErrInvalid
		}
		if t.Kind == "daily" && t.Weekday != 0 || t.Weekday < 0 || t.Weekday > 6 {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

// Next returns one strictly future occurrence in Asia/Shanghai, never a backlog.
// Next 按 Asia/Shanghai 返回单个严格未来时点，不生成错过时点的积压。
func (t TimingState) Next(after time.Time) (time.Time, error) {
	if e := t.Validate(); e != nil {
		return time.Time{}, e
	}
	if t.Kind == "once" {
		if t.At.After(after) {
			return t.At.UTC(), nil
		}
		return time.Time{}, nil
	}
	zone, e := time.LoadLocation("Asia/Shanghai")
	if e != nil {
		return time.Time{}, e
	}
	local := after.In(zone)
	h, _ := strconv.Atoi(t.Clock[:2])
	m, _ := strconv.Atoi(t.Clock[3:])
	next := time.Date(local.Year(), local.Month(), local.Day(), h, m, 0, 0, zone)
	if t.Kind == "weekly" {
		days := (t.Weekday - int(next.Weekday()) + 7) % 7
		next = next.AddDate(0, 0, days)
	}
	if !next.After(after) {
		days := 1
		if t.Kind == "weekly" {
			days = 7
		}
		next = next.AddDate(0, 0, days)
	}
	return next.UTC(), nil
}

type ScheduleState struct {
	ID, OrganizationID, InitiatorID, TaskID, Status string
	Timing                                          TimingState
	NextAt                                          time.Time
	Version                                         int64
	CreatedAt                                       time.Time
}
type Schedule struct{ state ScheduleState }

func RestoreSchedule(s ScheduleState) (Schedule, error) {
	s.CreatedAt = s.CreatedAt.UTC()
	s.NextAt = s.NextAt.UTC()
	s.Timing.At = s.Timing.At.UTC()
	if !identifier.MatchString(s.ID) || !identifier.MatchString(s.OrganizationID) || !identifier.MatchString(s.InitiatorID) || !identifier.MatchString(s.TaskID) || s.Version < 1 || s.CreatedAt.IsZero() || (s.Status != "active" && s.Status != "paused" && s.Status != "completed") {
		return Schedule{}, ErrInvalid
	}
	if e := s.Timing.Validate(); e != nil {
		return Schedule{}, e
	}
	if s.Status == "active" && s.NextAt.IsZero() {
		return Schedule{}, ErrInvalid
	}
	return Schedule{state: s}, nil
}
func NewSchedule(id string, task Task, timing TimingState, now time.Time) (Schedule, error) {
	next, e := timing.Next(now)
	if e != nil {
		return Schedule{}, e
	}
	if next.IsZero() {
		return Schedule{}, ErrInvalid
	}
	t := task.Snapshot()
	return RestoreSchedule(ScheduleState{ID: id, TaskID: t.ID, OrganizationID: t.OrganizationID, InitiatorID: t.InitiatorID, Timing: timing, NextAt: next, Status: "active", Version: 1, CreatedAt: now.UTC()})
}
func (s Schedule) Snapshot() ScheduleState { return s.state }
func (s *Schedule) Pause(expected int64) error {
	if s.state.Version != expected {
		return ErrConflict
	}
	if s.state.Status != "active" {
		return ErrConflict
	}
	s.state.Status = "paused"
	s.state.Version++
	return nil
}
func (s *Schedule) Resume(expected int64, now time.Time) error {
	if s.state.Version != expected || s.state.Status != "paused" {
		return ErrConflict
	}
	next, e := s.state.Timing.Next(now)
	if e != nil {
		return e
	}
	if next.IsZero() {
		return ErrConflict
	}
	s.state.NextAt = next
	s.state.Status = "active"
	s.state.Version++
	return nil
}
func (s *Schedule) Advance(expected int64, now time.Time) error {
	if s.state.Version != expected || s.state.Status != "active" || now.Before(s.state.NextAt) {
		return ErrConflict
	}
	next, e := s.state.Timing.Next(now)
	if e != nil {
		return e
	}
	s.state.NextAt = next
	if next.IsZero() {
		s.state.Status = "completed"
	}
	s.state.Version++
	return nil
}
