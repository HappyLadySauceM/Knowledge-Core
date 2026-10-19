package domain

import (
	"slices"
	"strings"
	"time"
)

type ExtractionConfigurationState struct {
	OrganizationID, AgentID, UpdatedBy string
	Version                            int64
}
type ExtractionConfiguration struct{ state ExtractionConfigurationState }

func RestoreExtractionConfiguration(s ExtractionConfigurationState) (ExtractionConfiguration, error) {
	if !validID(s.OrganizationID) || s.Version < 1 || (s.AgentID != "" && !validID(s.AgentID)) || (s.UpdatedBy != "" && !validID(s.UpdatedBy)) {
		return ExtractionConfiguration{}, ErrInvalid
	}
	return ExtractionConfiguration{state: s}, nil
}
func (c ExtractionConfiguration) Snapshot() ExtractionConfigurationState { return c.state }
func (c *ExtractionConfiguration) Configure(expected int64, agent, actor string) error {
	if expected != c.state.Version {
		return ErrConflict
	}
	if !validID(actor) || (agent != "" && !validID(agent)) {
		return ErrInvalid
	}
	c.state.AgentID = agent
	c.state.UpdatedBy = actor
	c.state.Version++
	return nil
}

type QuietWindowState struct {
	OrganizationID, GroupID, AuthorizerID string
	Enabled                               bool
	Version                               int64
}
type QuietWindow struct{ state QuietWindowState }

func RestoreQuietWindow(s QuietWindowState) (QuietWindow, error) {
	if !validID(s.OrganizationID) || !validID(s.GroupID) || s.Version < 1 || (s.AuthorizerID != "" && !validID(s.AuthorizerID)) || (s.Enabled && !validID(s.AuthorizerID)) {
		return QuietWindow{}, ErrInvalid
	}
	return QuietWindow{state: s}, nil
}
func (q QuietWindow) Snapshot() QuietWindowState { return q.state }
func (q *QuietWindow) Configure(expected int64, enabled bool, actor string) error {
	if expected != q.state.Version {
		return ErrConflict
	}
	if !validID(actor) {
		return ErrInvalid
	}
	q.state.Enabled = enabled
	q.state.AuthorizerID = actor
	q.state.Version++
	return nil
}

// QuietDue uses the latest human timestamp; newer human activity always resets the ten-minute boundary.
// QuietDue 只采用最新人类消息时刻；新增人类活动必然重置十分钟边界，不由页面或 Agent 回复驱动。
func QuietDue(latest, now time.Time) bool {
	return !latest.IsZero() && !now.Before(latest.Add(10*time.Minute))
}

type ExtractionState struct {
	ID, OrganizationID, GroupID, InitiatorID, AgentID, RunID, Trigger, Status, Failure string
	After, Through, Version                                                            int64
	MessageIDs, CandidateIDs                                                           []string
	CreatedAt, FinishedAt                                                              time.Time
}
type Extraction struct{ state ExtractionState }

func extractionState(s ExtractionState) (ExtractionState, error) {
	if !validID(s.ID) || !validID(s.OrganizationID) || !validID(s.GroupID) || !validID(s.InitiatorID) || !validID(s.AgentID) || (s.RunID != "" && !validID(s.RunID)) || s.After < 0 || s.Through <= s.After || s.Version < 1 || s.CreatedAt.IsZero() || len(s.MessageIDs) < 1 || len(s.MessageIDs) > 50 || len(s.CandidateIDs) > 10 || len(s.Failure) > 1000 {
		return s, ErrInvalid
	}
	if s.Trigger != "manual" && s.Trigger != "quiet" {
		return s, ErrInvalid
	}
	switch s.Status {
	case "queued":
		if !s.FinishedAt.IsZero() || len(s.CandidateIDs) > 0 {
			return s, ErrInvalid
		}
	case "succeeded", "failed", "blocked", "cancelled":
		if s.FinishedAt.IsZero() {
			return s, ErrInvalid
		}
	default:
		return s, ErrInvalid
	}
	for _, ids := range [][]string{s.MessageIDs, s.CandidateIDs} {
		seen := map[string]bool{}
		for _, id := range ids {
			if !validID(id) || seen[id] {
				return s, ErrInvalid
			}
			seen[id] = true
		}
	}
	s.MessageIDs = slices.Clone(s.MessageIDs)
	s.CandidateIDs = slices.Clone(s.CandidateIDs)
	s.CreatedAt = s.CreatedAt.UTC().Truncate(time.Microsecond)
	s.FinishedAt = s.FinishedAt.UTC().Truncate(time.Microsecond)
	return s, nil
}
func NewExtraction(s ExtractionState) (Extraction, error) {
	s.Version = 1
	s.Status = "queued"
	s.Failure = ""
	s.FinishedAt = time.Time{}
	s.CandidateIDs = nil
	return RestoreExtraction(s)
}
func RestoreExtraction(s ExtractionState) (Extraction, error) {
	s, e := extractionState(s)
	return Extraction{state: s}, e
}
func (e Extraction) Snapshot() ExtractionState {
	s := e.state
	s.MessageIDs = slices.Clone(s.MessageIDs)
	s.CandidateIDs = slices.Clone(s.CandidateIDs)
	return s
}
func (e *Extraction) LinkRun(expected int64, run string) error {
	if e.state.Version != expected || e.state.Status != "queued" || e.state.RunID != "" {
		return ErrConflict
	}
	if !validID(run) {
		return ErrInvalid
	}
	e.state.RunID = run
	e.state.Version++
	return nil
}
func (e *Extraction) Finish(expected int64, status, reason string, candidates []string, now time.Time) error {
	if e.state.Version != expected || e.state.Status != "queued" || e.state.RunID == "" {
		return ErrConflict
	}
	s := e.Snapshot()
	s.Status = status
	s.Failure = strings.TrimSpace(reason)
	s.CandidateIDs = slices.Clone(candidates)
	s.FinishedAt = now
	s.Version++
	if status == "queued" || now.Before(s.CreatedAt) {
		return ErrInvalid
	}
	s, err := extractionState(s)
	if err != nil {
		return err
	}
	e.state = s
	return nil
}
