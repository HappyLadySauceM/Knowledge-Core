package domain

import (
	"errors"
	"testing"
	"time"
)

func taskForTest(t *testing.T) Task {
	t.Helper()
	v, e := NewTask(TaskState{ID: "00000000-0000-0000-0000-000000000001", OrganizationID: "00000000-0000-0000-0000-000000000002", InitiatorID: "00000000-0000-0000-0000-000000000003", AgentID: "00000000-0000-0000-0000-000000000004", Title: "Draft", Instruction: "Revise the delegated target only", Delegation: DelegationState{Kind: "document", Action: "edit", Mode: "edit", Targets: []string{"00000000-0000-0000-0000-000000000005"}}, CreatedAt: time.Date(2026, 10, 17, 0, 0, 0, 0, time.UTC)})
	if e != nil {
		t.Fatal(e)
	}
	return v
}
func TestDelegationIsNarrowAndDetached(t *testing.T) {
	task := taskForTest(t)
	state := task.Snapshot()
	target := state.Delegation.Targets[0]
	state.Delegation.Targets[0] = "changed"
	if !task.Allows("document", "edit", target) || task.Allows("document", "publish", target) || task.Allows("document", "edit", "other") || task.Allows("attachment", "delete", target) {
		t.Fatal("delegation expanded")
	}
	state = task.Snapshot()
	state.Delegation.Mode = "publish"
	published, e := NewTask(state)
	if e != nil || !published.Allows("document", "publish", target) {
		t.Fatal(e)
	}
	for _, d := range []DelegationState{{Kind: "document", Action: "edit", Mode: "proposal"}, {Kind: "document", Action: "metadata", Mode: "edit"}, {Kind: "attachment", Action: "delete"}, {Kind: "attachment", Action: "replace", Targets: []string{target}}, {Kind: "document", Action: "edit", Mode: "edit", Targets: []string{target, target}}, {Kind: "attachment", Action: "generate", Targets: []string{target}}} {
		if d.Validate() == nil {
			t.Fatalf("invalid delegation accepted: %+v", d)
		}
	}
}
func TestLeaseCancelAndExpiryFenceLateCommits(t *testing.T) {
	task := taskForTest(t)
	now := task.Snapshot().CreatedAt
	run, e := NewRun("00000000-0000-0000-0000-000000000006", task, 1, now)
	if e != nil {
		t.Fatal(e)
	}
	if e = run.Start("worker", now, 30*time.Second); e != nil {
		t.Fatal(e)
	}
	fence := run.Snapshot().Fence
	if run.CheckLease("other", fence, now) == nil || run.CheckLease("worker", fence+1, now) == nil || run.CheckLease("worker", fence, now.Add(30*time.Second)) == nil {
		t.Fatal("invalid lease accepted")
	}
	if e = run.Renew("worker", fence, now.Add(10*time.Second), 30*time.Second); e != nil {
		t.Fatal(e)
	}
	if e = run.Cancel(now.Add(11 * time.Second)); e != nil {
		t.Fatal(e)
	}
	if !errors.Is(run.Finish("worker", fence, "succeeded", "late", "", now.Add(12*time.Second)), ErrLease) {
		t.Fatal("late commit accepted")
	}
	if run.Snapshot().Status != "cancelled" || run.Snapshot().Fence <= fence {
		t.Fatal("cancel did not fence")
	}
	expired, _ := NewRun("00000000-0000-0000-0000-000000000007", task, 2, now)
	_ = expired.Start("old", now, 30*time.Second)
	if expired.Expire(now.Add(29*time.Second)) == nil {
		t.Fatal("live lease expired")
	}
	if e = expired.Expire(now.Add(30 * time.Second)); e != nil || expired.Snapshot().Status != "failed" || expired.Start("new", now.Add(time.Minute), 30*time.Second) == nil {
		t.Fatal("expired run implicitly retried", e)
	}
	done, _ := NewRun("00000000-0000-0000-0000-000000000008", task, 3, now)
	_ = done.Start("worker", now, 30*time.Second)
	if e = done.Finish("worker", 1, "succeeded", "saved draft", "", now.Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	if done.Cancel(now.Add(2*time.Second)) == nil || done.Snapshot().Output != "saved draft" {
		t.Fatal("cancellation hid committed result")
	}
}
func TestShanghaiTimingSkipsBacklogAndPauseDoesNotChangeTask(t *testing.T) {
	now := time.Date(2026, 10, 17, 1, 0, 0, 0, time.UTC)
	timing := TimingState{Kind: "daily", Clock: "09:00"}
	next, e := timing.Next(now)
	if e != nil || !next.Equal(now.Add(24*time.Hour)) {
		t.Fatal(next, e)
	}
	week := TimingState{Kind: "weekly", Clock: "09:00", Weekday: int(time.Saturday)}
	next, e = week.Next(now)
	if e != nil || !next.Equal(now.Add(7*24*time.Hour)) {
		t.Fatal(next, e)
	}
	for _, clock := range []string{"+1:00", "-0:00", "24:00", "09:60", "9:00"} {
		if (TimingState{Kind: "daily", Clock: clock}).Validate() == nil {
			t.Fatal("invalid clock", clock)
		}
	}
	task := taskForTest(t)
	s, e := NewSchedule("00000000-0000-0000-0000-000000000009", task, timing, now)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Pause(1); e != nil {
		t.Fatal(e)
	}
	if s.Resume(1, now) == nil {
		t.Fatal("stale schedule version accepted")
	}
	later := now.Add(10 * 24 * time.Hour)
	if e = s.Resume(2, later); e != nil || !s.Snapshot().NextAt.After(later) {
		t.Fatal("schedule replayed missed times", e)
	}
	if s.Snapshot().InitiatorID != task.Snapshot().InitiatorID {
		t.Fatal("schedule changed principal")
	}
	once := TimingState{Kind: "once", At: now}
	if next, e = once.Next(now.Add(time.Second)); e != nil || !next.IsZero() {
		t.Fatal("missed once replayed", next, e)
	}
}
