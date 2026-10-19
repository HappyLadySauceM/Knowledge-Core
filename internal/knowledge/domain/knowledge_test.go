package domain

import (
	"errors"
	"strings"
	"testing"
)

func pendingCandidate(t *testing.T) Candidate {
	t.Helper()
	c, e := NewCandidate(CandidateState{ID: "candidate", OrganizationID: "org", DomainID: "domain", InitiatorID: "operator", Change: "new", Base: BaseState{Domain: 1}, Content: ContentState{Conclusion: "保存明确版本", Evidence: "message-1", Scope: "发布文档", Example: "保留草稿"}, Sources: []SourceState{{GroupID: "group", MessageIDs: []string{"message-1"}, References: []ReferenceState{{Kind: "document", ID: "document", Revision: 1}}}}})
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func TestDomainStableAliasesArchivedAndDetachedState(t *testing.T) {
	d, e := NewDomain(DomainState{ID: "domain", OrganizationID: "org", Name: "发布规则", Aliases: []string{"Release"}, Description: "明确的版本和发布边界", Maintainers: []string{"operator"}})
	if e != nil {
		t.Fatal(e)
	}
	if d.Snapshot().Policy != "review" || !d.Match(" release ") || d.Match("发布") || !d.CanMaintain("operator", "member") || d.CanMaintain("stranger", "member") {
		t.Fatal(d.Snapshot())
	}
	detached := d.Snapshot()
	detached.Aliases[0] = "hijack"
	detached.Maintainers[0] = "stranger"
	if !d.Match("release") || d.CanMaintain("stranger", "member") {
		t.Fatal("snapshot aliases mutable state")
	}
	s := d.Snapshot()
	s.Aliases = append(s.Aliases, "RELEASE")
	if e = d.Change(1, s); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	s = d.Snapshot()
	s.Archived = true
	if e = d.Change(1, s); e != nil {
		t.Fatal(e)
	}
	if d.Match("release") {
		t.Fatal("archived domain matched")
	}
	if e = d.Change(1, s); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
}
func TestPartialKnowledgeReviewCannotApplyTwiceAndSkillUsesCurrentBases(t *testing.T) {
	c := pendingCandidate(t)
	before := c.Snapshot()
	view := c.Snapshot()
	view.Content.Conclusion = "hijack"
	view.Sources[0].MessageIDs[0] = "other"
	view.Sources[0].References[0].Revision = 99
	if c.Snapshot().Sources[0].MessageIDs[0] != "message-1" || c.Snapshot().Sources[0].References[0].Revision != 1 {
		t.Fatal("mutable snapshot")
	}
	if e := c.ApplyKnowledge(1, before.Base, "entry", 1, 1, false); e != nil {
		t.Fatal(e)
	}
	s := c.Snapshot()
	if s.Status != "pending" || !s.KnowledgeApplied || s.Version != 2 {
		t.Fatal(s)
	}
	if e := c.ApplyKnowledge(2, s.Base, "entry", 2, 2, false); !errors.Is(e, ErrConflict) {
		t.Fatal("knowledge repeated", e)
	}
	if e := c.Correct(2, s.Content, "new Skill"); !errors.Is(e, ErrConflict) {
		t.Fatal("applied knowledge edited", e)
	}
	stale := s.Base
	stale.Document++
	if e := c.AcceptSkill(2, stale, "skill", 1); !errors.Is(e, ErrConflict) {
		t.Fatal(e)
	}
	if e := c.AcceptSkill(2, s.Base, "skill", 1); e != nil {
		t.Fatal(e)
	}
	if c.Snapshot().Status != "accepted" || c.Snapshot().Applied.Knowledge != 1 || c.Snapshot().Applied.Skill != 1 {
		t.Fatal(c.Snapshot())
	}
	if e := c.AcceptSkill(2, s.Base, "skill", 1); !errors.Is(e, ErrConflict) {
		t.Fatal("second reviewer accepted", e)
	}
	other := pendingCandidate(t)
	if e := other.ApplyKnowledge(1, before.Base, "entry", 1, 1, false); e != nil {
		t.Fatal(e)
	}
	if e := other.CorrectSkill(2, "保留已经生效的知识，仅修改待审 Skill"); e != nil {
		t.Fatal(e)
	}
	if other.Snapshot().Applied.Knowledge != 1 || other.Snapshot().Content.Conclusion != before.Content.Conclusion {
		t.Fatal("editing Skill rewrote knowledge")
	}
	if e := other.Reject(3, "不采纳 Skill"); e != nil {
		t.Fatal(e)
	}
	if !other.Snapshot().KnowledgeApplied || other.Snapshot().Status != "rejected" {
		t.Fatal("rejecting Skill rolled knowledge back")
	}
}
func TestPendingSkillCanRecheckOnlySkillBaseWithoutRetargetingAppliedKnowledge(t *testing.T) {
	c := pendingCandidate(t)
	if e := c.ApplyKnowledge(1, c.Snapshot().Base, "entry", 1, 1, false); e != nil {
		t.Fatal(e)
	}
	b := c.Snapshot().Base
	bad := b
	bad.Knowledge = 2
	if e := c.Recheck(2, "domain", bad); !errors.Is(e, ErrConflict) {
		t.Fatal("rebase rewrote applied knowledge", e)
	}
	b.SkillID = "skill"
	b.Skill = 2
	b.Domain = 3
	if e := c.Recheck(2, "domain", b); e != nil {
		t.Fatal(e)
	}
	if e := c.AcceptSkill(3, b, "skill", 3); e != nil {
		t.Fatal(e)
	}
	if c.Snapshot().Applied.Knowledge != 1 || c.Snapshot().Applied.Document != 1 {
		t.Fatal("knowledge reapplied during Skill review")
	}
}
func TestDuplicateDoesNotCreateRevisionAndUnknownNeedsExplicitCorrection(t *testing.T) {
	draft := pendingCandidate(t).Snapshot()
	draft.Change = "duplicate"
	draft.Base = BaseState{Domain: 1, KnowledgeID: "entry", Knowledge: 2, Document: 4, SkillID: "skill", Skill: 3}
	c, e := NewCandidate(draft)
	if e != nil {
		t.Fatal(e)
	}
	if e = c.ApplyKnowledge(1, draft.Base, "entry", 3, 5, true); !errors.Is(e, ErrInvalid) {
		t.Fatal("duplicate rewrote history", e)
	}
	if e = c.ApplyKnowledge(1, draft.Base, "entry", 2, 4, true); e != nil {
		t.Fatal(e)
	}
	if c.Snapshot().Status != "accepted" || c.Snapshot().Base.Knowledge != 2 || c.Snapshot().Base.Document != 4 {
		t.Fatal(c.Snapshot())
	}
	unknown := pendingCandidate(t).Snapshot()
	unknown.Change = "unknown"
	u, e := NewCandidate(unknown)
	if e != nil {
		t.Fatal(e)
	}
	if e = u.ApplyKnowledge(1, u.Snapshot().Base, "entry", 1, 1, false); !errors.Is(e, ErrInvalid) {
		t.Fatal(e)
	}
	if e = u.CorrectSkill(1, "只调整 Skill，未核对矛盾知识"); e != nil {
		t.Fatal(e)
	}
	if e = u.ApplyKnowledge(2, u.Snapshot().Base, "entry", 1, 1, false); !errors.Is(e, ErrInvalid) {
		t.Fatal("Skill edit approved unknown knowledge", e)
	}
	if e = u.Correct(2, unknown.Content, "经人工核对的步骤"); e != nil {
		t.Fatal(e)
	}
	if e = u.ApplyKnowledge(3, u.Snapshot().Base, "entry", 1, 1, false); e != nil {
		t.Fatal(e)
	}
}
func TestAutomaticReviewRequiresEveryServerCheckAndNoQuestions(t *testing.T) {
	d, e := NewDomain(DomainState{ID: "domain", OrganizationID: "org", Name: "发布", Description: "固定文档修订", Maintainers: []string{"operator"}, Policy: "knowledge"})
	if e != nil {
		t.Fatal(e)
	}
	c := pendingCandidate(t)
	all := AutomaticChecks{ExactDomain: true, BasesCurrent: true, EvidenceVerified: true, SourcesCompatible: true, SafetyVerified: true, DocumentUnchanged: true}
	if got := c.AutomaticMode(d, all); got != "knowledge" {
		t.Fatal(got)
	}
	checks := []AutomaticChecks{all, all, all, all, all, all}
	checks[0].ExactDomain = false
	checks[1].BasesCurrent = false
	checks[2].EvidenceVerified = false
	checks[3].SourcesCompatible = false
	checks[4].SafetyVerified = false
	checks[5].DocumentUnchanged = false
	for _, check := range checks {
		if c.AutomaticMode(d, check) != "review" {
			t.Fatal("unsafe automatic approval", check)
		}
	}
	state := c.Snapshot()
	state.Content.Questions = []string{"是否仍然适用？"}
	questions, e := NewCandidate(state)
	if e != nil {
		t.Fatal(e)
	}
	if questions.AutomaticMode(d, all) != "review" {
		t.Fatal("unresolved question auto-applied")
	}
}
func TestOversizedCandidateIsRetainedButFormalArticleIsBounded(t *testing.T) {
	s := pendingCandidate(t).Snapshot()
	s.Content.Conclusion = strings.Repeat("界", 64000)
	s.Content.Evidence = strings.Repeat("证", 64000)
	s.Content.Example = strings.Repeat("例", 64000)
	c, e := NewCandidate(s)
	if e != nil {
		t.Fatal("oversized candidate lost", e)
	}
	if len(RenderContent(c.Snapshot().Content)) <= MaxBodyBytes {
		t.Fatal("not an oversized candidate")
	}
	if e = c.ApplyKnowledge(1, s.Base, "entry", 1, 1, false); !errors.Is(e, ErrInvalid) {
		t.Fatal("oversized Article accepted", e)
	}
	if c.Snapshot().Status != "pending" || c.Snapshot().KnowledgeApplied {
		t.Fatal("failed review changed candidate")
	}
}
func TestKnowledgeVersionCopiesContentWithoutMutableSourceHistory(t *testing.T) {
	c := pendingCandidate(t).Snapshot().Content
	c.Questions = []string{"待确认"}
	c.Fragments = []FragmentState{{ID: "fragment", Title: "讨论片段", Text: "固定来源", SourceMessageIDs: []string{"message-1"}}}
	v, e := NewKnowledgeVersion(VersionState{EntryID: "entry", Version: 1, DocumentRevision: 2, Content: c})
	if e != nil {
		t.Fatal(e)
	}
	c.Questions[0] = "修改"
	c.Fragments[0].SourceMessageIDs[0] = "other"
	view := v.Snapshot()
	view.Content.Fragments[0].SourceMessageIDs[0] = "hijack"
	if v.Snapshot().Content.Questions[0] != "待确认" || v.Snapshot().Content.Fragments[0].SourceMessageIDs[0] != "message-1" {
		t.Fatal("immutable content aliases caller memory")
	}
}
func TestEntryStatusAndSkillRestoreKeepContentHistoryIndependent(t *testing.T) {
	entry, e := NewEntry(EntryState{ID: "entry", OrganizationID: "org", DomainID: "domain", DocumentID: "document", Title: "发布", DocumentRevision: 2})
	if e != nil {
		t.Fatal(e)
	}
	if e = entry.SetStatus(1, "disabled"); e != nil {
		t.Fatal(e)
	}
	if entry.Snapshot().Revision != 1 || entry.Snapshot().Version != 2 {
		t.Fatal(entry.Snapshot())
	}
	if e = entry.Advance(2, 3); !errors.Is(e, ErrForbidden) {
		t.Fatal(e)
	}
	if e = entry.SetStatus(2, "active"); e != nil {
		t.Fatal(e)
	}
	if e = entry.Advance(3, 3); e != nil {
		t.Fatal(e)
	}
	if entry.Snapshot().Revision != 2 {
		t.Fatal(entry.Snapshot())
	}
	skill, e := NewSkill(SkillState{ID: "skill", OrganizationID: "org", DomainID: "domain", Name: "发布步骤", Description: "依据知识检查版本", Instruction: "仅保存草稿，不扩大权限", Knowledge: []KnowledgePinState{{ID: "entry", Version: 1}}})
	if e != nil {
		t.Fatal(e)
	}
	old := skill.Snapshot()
	copy := skill.Snapshot()
	copy.Knowledge[0].Version = 99
	if skill.Snapshot().Knowledge[0].Version != 1 {
		t.Fatal("mutable Skill pins")
	}
	if e = skill.Revise(1, old.Name, old.Description, "明确发布前再次核对权限", []KnowledgePinState{{ID: "entry", Version: 2}}); e != nil {
		t.Fatal(e)
	}
	if e = skill.RestoreInstruction(2, old); e != nil {
		t.Fatal(e)
	}
	if skill.Snapshot().Revision != 3 || skill.Snapshot().Knowledge[0].Version != 1 || old.Revision != 1 {
		t.Fatal("history moved", skill.Snapshot(), old)
	}
	builtin, e := NewSkill(SkillState{ID: "writing", Builtin: true, Name: "写作", Description: "组织明确委托内容", Instruction: "保持任务目标与动作边界"})
	if e != nil {
		t.Fatal(e)
	}
	if e = builtin.SetStatus(1, "disabled"); !errors.Is(e, ErrForbidden) {
		t.Fatal("builtin mutated", e)
	}
}
