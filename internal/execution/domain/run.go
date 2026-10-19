package domain

import "time"

type RunState struct {
	ID, TaskID, OrganizationID, Status, WorkerID string
	Number, Fence                                int64
	LeaseUntil, CreatedAt, StartedAt, FinishedAt time.Time
	Output, Failure                              string
}
type Run struct{ state RunState }

func terminal(s string) bool {
	switch s {
	case "succeeded", "failed", "cancelled", "conflicted", "blocked":
		return true
	}
	return false
}
func RestoreRun(s RunState) (Run, error) {
	s.CreatedAt = s.CreatedAt.UTC()
	s.StartedAt = s.StartedAt.UTC()
	s.FinishedAt = s.FinishedAt.UTC()
	s.LeaseUntil = s.LeaseUntil.UTC()
	if !identifier.MatchString(s.ID) || !identifier.MatchString(s.TaskID) || !identifier.MatchString(s.OrganizationID) || s.Number < 1 || s.Fence < 0 || s.CreatedAt.IsZero() || !validText(s.Output, 512<<10, false) || !validText(s.Failure, 2000, false) {
		return Run{}, ErrInvalid
	}
	if s.Status != "queued" && s.Status != "running" && !terminal(s.Status) {
		return Run{}, ErrInvalid
	}
	if s.Status == "running" && (s.WorkerID == "" || s.Fence < 1 || s.LeaseUntil.IsZero() || s.StartedAt.IsZero() || !s.FinishedAt.IsZero()) {
		return Run{}, ErrInvalid
	}
	if s.Status == "queued" && (s.WorkerID != "" || s.Fence != 0 || !s.LeaseUntil.IsZero() || !s.StartedAt.IsZero() || !s.FinishedAt.IsZero()) {
		return Run{}, ErrInvalid
	}
	if terminal(s.Status) && (s.FinishedAt.IsZero() || s.WorkerID != "" || !s.LeaseUntil.IsZero()) {
		return Run{}, ErrInvalid
	}
	return Run{state: s}, nil
}
func NewRun(id string, task Task, number int64, now time.Time) (Run, error) {
	s := task.Snapshot()
	return RestoreRun(RunState{ID: id, TaskID: s.ID, OrganizationID: s.OrganizationID, Number: number, Status: "queued", CreatedAt: now.UTC()})
}
func (r Run) Snapshot() RunState { return r.state }
func (r Run) Terminal() bool     { return terminal(r.state.Status) }
func (r *Run) Start(worker string, now time.Time, lease time.Duration) error {
	if r.state.Status != "queued" || worker == "" || lease <= 0 || lease > time.Minute {
		return ErrConflict
	}
	r.state.Status = "running"
	r.state.WorkerID = worker
	r.state.Fence++
	r.state.StartedAt = now.UTC()
	r.state.LeaseUntil = now.Add(lease).UTC()
	return nil
}
func (r Run) CheckLease(worker string, fence int64, now time.Time) error {
	if r.state.Status != "running" || r.state.WorkerID != worker || r.state.Fence != fence || !now.Before(r.state.LeaseUntil) {
		return ErrLease
	}
	return nil
}
func (r *Run) Renew(worker string, fence int64, now time.Time, lease time.Duration) error {
	if e := r.CheckLease(worker, fence, now); e != nil {
		return e
	}
	if lease <= 0 || lease > time.Minute {
		return ErrInvalid
	}
	r.state.LeaseUntil = now.Add(lease).UTC()
	return nil
}
func (r *Run) Finish(worker string, fence int64, status, output, failure string, now time.Time) error {
	if e := r.CheckLease(worker, fence, now); e != nil {
		return e
	}
	if !terminal(status) || status == "cancelled" || !validText(output, 512<<10, false) || !validText(failure, 2000, false) {
		return ErrInvalid
	}
	r.state.Status = status
	r.state.Output = output
	r.state.Failure = failure
	r.state.FinishedAt = now.UTC()
	r.state.WorkerID = ""
	r.state.LeaseUntil = time.Time{}
	return nil
}
func (r *Run) Cancel(now time.Time) error {
	if r.Terminal() {
		return ErrConflict
	}
	r.state.Status = "cancelled"
	r.state.Fence++
	r.state.FinishedAt = now.UTC()
	r.state.WorkerID = ""
	r.state.LeaseUntil = time.Time{}
	return nil
}

// Expire stops an abandoned run without blindly repeating model or business operations.
// Expire 终止无人续租的执行，不盲目重复模型请求或业务操作。
func (r *Run) Expire(now time.Time) error {
	if r.state.Status != "running" || now.Before(r.state.LeaseUntil) {
		return ErrConflict
	}
	r.state.Status = "failed"
	r.state.Failure = "worker lease expired; inspect committed operations before manual retry"
	r.state.Fence++
	r.state.FinishedAt = now.UTC()
	r.state.WorkerID = ""
	r.state.LeaseUntil = time.Time{}
	return nil
}
