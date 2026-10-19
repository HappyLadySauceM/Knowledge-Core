package domain

import "slices"

type KnowledgePinState struct {
	ID      string
	Version int64
}
type SkillState struct {
	ID, OrganizationID, DomainID, Name, Description, Instruction, Status string
	Version, Revision                                                    int64
	Builtin                                                              bool
	Knowledge                                                            []KnowledgePinState
}
type Skill struct{ state SkillState }

func cloneSkill(s SkillState) SkillState { s.Knowledge = slices.Clone(s.Knowledge); return s }
func skillState(s SkillState) (SkillState, error) {
	if !validID(s.ID) || !text(s.Name, 100) || !text(s.Description, 2000) || !text(s.Instruction, 16000) || s.Version < 1 || s.Revision < 1 || (s.Status != "active" && s.Status != "disabled") {
		return SkillState{}, ErrInvalid
	}
	if s.Builtin {
		if s.OrganizationID != "" || s.DomainID != "" || len(s.Knowledge) > 0 {
			return SkillState{}, ErrInvalid
		}
	} else if !validID(s.OrganizationID) || (s.DomainID != "" && !validID(s.DomainID)) {
		return SkillState{}, ErrInvalid
	}
	if len(s.Knowledge) > 20 {
		return SkillState{}, ErrInvalid
	}
	pins := map[string]bool{}
	for _, p := range s.Knowledge {
		if !validID(p.ID) || p.Version < 1 || pins[p.ID] {
			return SkillState{}, ErrInvalid
		}
		pins[p.ID] = true
	}
	return cloneSkill(s), nil
}
func NewSkill(s SkillState) (Skill, error) {
	s.Version = 1
	s.Revision = 1
	s.Status = "active"
	return RestoreSkill(s)
}
func RestoreSkill(s SkillState) (Skill, error) { s, e := skillState(s); return Skill{state: s}, e }
func (s Skill) Snapshot() SkillState           { return cloneSkill(s.state) }
func (s *Skill) Revise(expected int64, name, description, instruction string, pins []KnowledgePinState) error {
	if s.state.Builtin {
		return ErrForbidden
	}
	if expected != s.state.Version {
		return ErrConflict
	}
	if s.state.Status != "active" {
		return ErrForbidden
	}
	next := s.Snapshot()
	next.Name = name
	next.Description = description
	next.Instruction = instruction
	next.Knowledge = slices.Clone(pins)
	next.Version++
	next.Revision++
	validated, e := skillState(next)
	if e != nil {
		return e
	}
	s.state = validated
	return nil
}
func (s *Skill) SetStatus(expected int64, status string) error {
	if s.state.Builtin {
		return ErrForbidden
	}
	if expected != s.state.Version {
		return ErrConflict
	}
	if status != "active" && status != "disabled" {
		return ErrInvalid
	}
	s.state.Status = status
	s.state.Version++
	return nil
}

// RestoreInstruction appends a revision; it never repoints an old execution or mutates a historical instruction.
// RestoreInstruction 追加修订，不移动旧执行快照，也不修改历史指令。
func (s *Skill) RestoreInstruction(expected int64, old SkillState) error {
	if s.state.Builtin {
		return ErrForbidden
	}
	if old.ID != s.state.ID || old.OrganizationID != s.state.OrganizationID || old.DomainID != s.state.DomainID || old.Revision < 1 || old.Revision > s.state.Revision {
		return ErrInvalid
	}
	return s.Revise(expected, old.Name, old.Description, old.Instruction, old.Knowledge)
}
