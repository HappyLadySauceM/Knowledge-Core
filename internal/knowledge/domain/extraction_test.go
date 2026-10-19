package domain

import (
	"errors"
	"testing"
	"time"
)

func TestQuietBoundaryAndExtractionCASDoNotDependOnBrowser(t *testing.T) {
	now := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	if QuietDue(time.Time{}, now) || QuietDue(now, now.Add(10*time.Minute-time.Nanosecond)) || !QuietDue(now, now.Add(10*time.Minute)) || QuietDue(now.Add(time.Second), now.Add(10*time.Minute)) {
		t.Fatal("quiet human boundary")
	}
	settings, e := RestoreExtractionConfiguration(ExtractionConfigurationState{OrganizationID: "org", Version: 1})
	if e != nil {
		t.Fatal(e)
	}
	if e = settings.Configure(1, "agent", "human"); e != nil {
		t.Fatal(e)
	}
	if e = settings.Configure(1, "other", "human"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	quiet, e := RestoreQuietWindow(QuietWindowState{OrganizationID: "org", GroupID: "group", Version: 1})
	if e != nil {
		t.Fatal(e)
	}
	if e = quiet.Configure(1, true, "human"); e != nil || quiet.Snapshot().AuthorizerID != "human" {
		t.Fatal(quiet, e)
	}
	job, e := NewExtraction(ExtractionState{ID: "extraction", OrganizationID: "org", GroupID: "group", InitiatorID: "human", AgentID: "agent", Trigger: "quiet", After: 4, Through: 8, MessageIDs: []string{"message-5", "message-8"}, CreatedAt: now})
	if e != nil {
		t.Fatal(e)
	}
	snapshot := job.Snapshot()
	snapshot.MessageIDs[0] = "forged"
	if job.Snapshot().MessageIDs[0] != "message-5" {
		t.Fatal("mutable extraction snapshot")
	}
	if e = job.Finish(1, "succeeded", "", nil, now); !errors.Is(e, ErrConflict) {
		t.Fatal("finished without queue run", e)
	}
	if e = job.LinkRun(1, "run"); e != nil {
		t.Fatal(e)
	}
	if e = job.LinkRun(2, "other-run"); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if e = job.Finish(2, "succeeded", "", []string{"candidate"}, now.Add(time.Second)); e != nil {
		t.Fatal(e)
	}
	snapshot = job.Snapshot()
	snapshot.CandidateIDs[0] = "forged"
	if job.Snapshot().CandidateIDs[0] != "candidate" {
		t.Fatal("mutable results")
	}
	if e = job.Finish(3, "failed", "late worker", nil, now.Add(time.Minute)); !errors.Is(e, ErrConflict) {
		t.Fatal("terminal state rewritten", e)
	}
}
