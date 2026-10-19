package domain

import (
	"errors"
	"testing"
)

func TestExactConclusionNeedsSameScopeAndNeverTreatsEvidenceAsNewContent(t *testing.T) {
	original := ContentState{Conclusion: "先审核再发布", Scope: "公开文档", Evidence: "旧证据"}
	repeated := original
	repeated.Evidence = "不同消息的独立证据"
	if !SameConclusion(original, repeated) {
		t.Fatal("independent evidence changed conclusion identity")
	}
	repeated.Scope = "私有草稿"
	if SameConclusion(original, repeated) {
		t.Fatal("different scope was merged")
	}
	repeated = original
	repeated.Conclusion = "可以先发布"
	if SameConclusion(original, repeated) || SameConclusion(ContentState{}, ContentState{}) {
		t.Fatal("different or empty conclusions were merged")
	}
}

func TestDuplicateBindingPreservesSourcesAndChecksDecisionVersion(t *testing.T) {
	candidate := pendingCandidate(t)
	before := candidate.Snapshot()
	base := BaseState{Domain: 1, KnowledgeID: "entry", Knowledge: 2, Document: 3}
	stale := base
	stale.Domain = 2
	if err := candidate.BindDuplicate(1, stale); !errors.Is(err, ErrConflict) {
		t.Fatal("domain baseline drift accepted", err)
	}
	if err := candidate.BindDuplicate(1, base); err != nil {
		t.Fatal(err)
	}
	state := candidate.Snapshot()
	if state.Change != "duplicate" || state.Version != 2 || state.Sources[0].MessageIDs[0] != before.Sources[0].MessageIDs[0] || state.Content.Conclusion != before.Content.Conclusion {
		t.Fatal(state)
	}
	if err := candidate.ApplyKnowledge(1, base, "entry", 2, 3, true); !errors.Is(err, ErrConflict) {
		t.Fatal("stale decision accepted", err)
	}
	if err := candidate.ApplyKnowledge(2, base, "entry", 2, 3, true); err != nil {
		t.Fatal(err)
	}
	if candidate.Snapshot().Status != "accepted" || candidate.Snapshot().Applied.SkillID != "" {
		t.Fatal(candidate.Snapshot())
	}
}
