package domain

import (
	"slices"
	"strings"
)

type BaseState struct {
	KnowledgeID, SkillID               string
	Knowledge, Document, Skill, Domain int64
}
type AppliedState struct {
	KnowledgeID, SkillID                     string
	Knowledge, Document, Skill, FromDocument int64
}
type CandidateState struct {
	ID, OrganizationID, DomainID, InitiatorID, Change, Reason, Status, ReviewReason, SkillInstruction string
	Content                                                                                           ContentState
	Sources                                                                                           []SourceState
	Base                                                                                              BaseState
	Applied                                                                                           AppliedState
	Version                                                                                           int64
	KnowledgeApplied, Edited, SkillEdited                                                             bool
}
type Candidate struct{ state CandidateState }

func validBase(b BaseState) bool {
	if b.Domain < 0 || b.Knowledge < 0 || b.Document < 0 || b.Skill < 0 {
		return false
	}
	if b.KnowledgeID == "" {
		if b.Knowledge != 0 || b.Document != 0 {
			return false
		}
	} else if !validID(b.KnowledgeID) || b.Knowledge < 1 || b.Document < 1 {
		return false
	}
	return (b.SkillID == "" && b.Skill == 0) || (validID(b.SkillID) && b.Skill > 0)
}
func candidateState(s CandidateState) (CandidateState, error) {
	if !validID(s.ID) || !validID(s.OrganizationID) || !validID(s.InitiatorID) || s.Version < 1 || !validBase(s.Base) {
		return CandidateState{}, ErrInvalid
	}
	if (s.DomainID == "" && s.Base.Domain != 0) || (s.DomainID != "" && (!validID(s.DomainID) || s.Base.Domain < 1)) {
		return CandidateState{}, ErrInvalid
	}
	switch s.Change {
	case "new", "supplement", "correction", "duplicate", "conflict", "unknown":
	default:
		return CandidateState{}, ErrInvalid
	}
	switch s.Status {
	case "pending", "accepted", "rejected", "merged":
	default:
		return CandidateState{}, ErrInvalid
	}
	if len(s.Reason) > 8000 || len(s.ReviewReason) > 8000 || len(s.SkillInstruction) > 64000 {
		return CandidateState{}, ErrInvalid
	}
	if s.SkillInstruction != "" && !text(s.SkillInstruction, 16000) {
		return CandidateState{}, ErrInvalid
	}
	if e := validateContent(s.Content, false); e != nil {
		return CandidateState{}, e
	}
	if e := validateSources(s.Sources); e != nil {
		return CandidateState{}, e
	}
	if s.Status == "accepted" && !s.KnowledgeApplied {
		return CandidateState{}, ErrInvalid
	}
	if s.KnowledgeApplied {
		if !validID(s.Applied.KnowledgeID) || s.Applied.Knowledge < 1 || s.Applied.Document < 1 || s.Base.KnowledgeID != s.Applied.KnowledgeID || s.Base.Knowledge != s.Applied.Knowledge || s.Base.Document != s.Applied.Document {
			return CandidateState{}, ErrInvalid
		}
	}
	s.Content = cloneContent(s.Content)
	s.Sources = cloneSources(s.Sources)
	return s, nil
}
func NewCandidate(s CandidateState) (Candidate, error) {
	s.Version = 1
	s.Status = "pending"
	s.KnowledgeApplied = false
	s.Applied = AppliedState{}
	s.Edited = false
	s.SkillEdited = false
	return RestoreCandidate(s)
}
func RestoreCandidate(s CandidateState) (Candidate, error) {
	s, e := candidateState(s)
	return Candidate{state: s}, e
}
func (c Candidate) Snapshot() CandidateState {
	s := c.state
	s.Content = cloneContent(s.Content)
	s.Sources = cloneSources(s.Sources)
	return s
}
func (c Candidate) pending(expected int64) error {
	if expected != c.state.Version || c.state.Status != "pending" {
		return ErrConflict
	}
	return nil
}
func (c *Candidate) Correct(expected int64, content ContentState, skillInstruction string) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if c.state.KnowledgeApplied {
		return ErrConflict
	}
	if e := validateContent(content, false); e != nil {
		return e
	}
	if skillInstruction != "" && !text(skillInstruction, 16000) {
		return ErrInvalid
	}
	c.state.Content = cloneContent(content)
	c.state.SkillInstruction = skillInstruction
	c.state.Edited = true
	c.state.Version++
	return nil
}

// CorrectSkill edits only the pending instruction, including after knowledge has already been applied.
// CorrectSkill 仅修改待审指令，知识已生效时也不会重新改写正文。
func (c *Candidate) CorrectSkill(expected int64, instruction string) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if !text(instruction, 16000) {
		return ErrInvalid
	}
	c.state.SkillInstruction = instruction
	c.state.SkillEdited = true
	c.state.Version++
	return nil
}
func (c *Candidate) Recheck(expected int64, domainID string, base BaseState) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if c.state.KnowledgeApplied && (domainID != c.state.DomainID || base.KnowledgeID != c.state.Applied.KnowledgeID || base.Knowledge != c.state.Applied.Knowledge || base.Document != c.state.Applied.Document) {
		return ErrConflict
	}
	if !validID(domainID) || base.Domain < 1 || !validBase(base) {
		return ErrInvalid
	}
	c.state.DomainID = domainID
	c.state.Base = base
	c.state.Version++
	return nil
}

// BindDuplicate associates an unbound candidate with an exact existing conclusion under the review barrier.
// BindDuplicate 在审核屏障内把未绑定候选关联到精确重复结论，不改变原来源或授予读取权限。
func (c *Candidate) BindDuplicate(expected int64, base BaseState) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if c.state.KnowledgeApplied || c.state.Edited || c.state.Base.KnowledgeID != "" || base.KnowledgeID == "" || !validBase(base) || base.Domain != c.state.Base.Domain {
		return ErrConflict
	}
	if c.state.Change == "correction" || c.state.Change == "conflict" || c.state.Change == "unknown" {
		return ErrInvalid
	}
	c.state.Base = base
	c.state.Change = "duplicate"
	c.state.Version++
	return nil
}

// ApplyKnowledge records the partial-review state without allowing the same content to be applied twice.
// ApplyKnowledge 显式记录知识已生效状态，禁止后续 Skill 审核重复写入相同正文。
func (c *Candidate) ApplyKnowledge(expected int64, current BaseState, entryID string, knowledgeRevision, documentRevision int64, duplicate bool) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if c.state.KnowledgeApplied || c.state.DomainID == "" || current != c.state.Base {
		return ErrConflict
	}
	if (c.state.Change == "conflict" || c.state.Change == "unknown") && !c.state.Edited {
		return ErrInvalid
	}
	if e := validateContent(c.state.Content, true); e != nil {
		return e
	}
	if !validID(entryID) || (current.KnowledgeID != "" && current.KnowledgeID != entryID) {
		return ErrInvalid
	}
	if !duplicate && c.state.Change == "duplicate" && !c.state.Edited {
		return ErrInvalid
	}
	if duplicate {
		if c.state.Change != "duplicate" || current.KnowledgeID == "" || knowledgeRevision != current.Knowledge || documentRevision != current.Document {
			return ErrInvalid
		}
	} else if knowledgeRevision != current.Knowledge+1 || documentRevision != current.Document+1 {
		return ErrConflict
	}
	c.state.Applied = AppliedState{KnowledgeID: entryID, Knowledge: knowledgeRevision, Document: documentRevision, FromDocument: current.Document}
	c.state.Base.KnowledgeID = entryID
	c.state.Base.Knowledge = knowledgeRevision
	c.state.Base.Document = documentRevision
	c.state.KnowledgeApplied = true
	c.state.Version++
	if duplicate {
		c.state.Status = "accepted"
	}
	return nil
}
func (c *Candidate) AcceptSkill(expected int64, current BaseState, skillID string, skillRevision int64) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	if !c.state.KnowledgeApplied || current != c.state.Base {
		return ErrConflict
	}
	if !validID(skillID) || (current.SkillID != "" && skillID != current.SkillID) || skillRevision != current.Skill+1 {
		return ErrInvalid
	}
	c.state.Applied.SkillID = skillID
	c.state.Applied.Skill = skillRevision
	c.state.Base.SkillID = skillID
	c.state.Base.Skill = skillRevision
	c.state.Status = "accepted"
	c.state.Version++
	return nil
}
func (c *Candidate) Reject(expected int64, reason string) error {
	if e := c.pending(expected); e != nil {
		return e
	}
	reason = strings.TrimSpace(reason)
	if !text(reason, 2000) {
		return ErrInvalid
	}
	c.state.ReviewReason = reason
	c.state.Status = "rejected"
	c.state.Version++
	return nil
}

type AutomaticChecks struct{ ExactDomain, BasesCurrent, EvidenceVerified, SourcesCompatible, SafetyVerified, DocumentUnchanged bool }

// AutomaticMode requires server-side checks in addition to a model's proposed classification.
// AutomaticMode 除模型建议外还要求服务端校验，模型的“无矛盾”声明本身不构成许可。
func (c Candidate) AutomaticMode(d Domain, checks AutomaticChecks) string {
	if validateContent(c.state.Content, true) != nil {
		return "review"
	}
	s := d.Snapshot()
	if c.state.Status != "pending" || c.state.KnowledgeApplied || c.state.Edited || c.state.SkillEdited || s.Archived || s.ID != c.state.DomainID || s.OrganizationID != c.state.OrganizationID || s.Version != c.state.Base.Domain || s.Policy == "review" || !checks.ExactDomain || !checks.BasesCurrent || !checks.EvidenceVerified || !checks.SourcesCompatible || !checks.SafetyVerified || !checks.DocumentUnchanged || len(c.state.Content.Questions) > 0 || !slices.Contains([]string{"new", "supplement", "duplicate"}, c.state.Change) {
		return "review"
	}
	return s.Policy
}
