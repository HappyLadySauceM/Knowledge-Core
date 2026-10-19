package domain

import (
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalid   = errors.New("invalid task, target or action")
	ErrForbidden = errors.New("task delegation is no longer authorized")
	ErrNotFound  = errors.New("task or run not found")
	ErrConflict  = errors.New("task, target or run changed")
	ErrCapacity  = errors.New("execution queue is full")
	ErrLease     = errors.New("execution lease is no longer valid")
)
var identifier = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type DelegationState struct {
	Kind, Action, Mode                           string
	Targets, DocumentReferences, AssetReferences []string
	AllowPublicReplacement                       bool
	ReplacementAssetID                           string
}
type TaskState struct {
	ID, OrganizationID, InitiatorID, AgentID, Title, Instruction string
	Delegation                                                   DelegationState
	SourceGroupID, SourceMessageID                               string
	CreatedAt                                                    time.Time
}
type Task struct{ state TaskState }

func validText(s string, max int, required bool) bool {
	return utf8.ValidString(s) && len(s) <= max && (!required || strings.TrimSpace(s) != "")
}
func uniqueIDs(ids []string) bool {
	if len(ids) > 30 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !identifier.MatchString(id) || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func (d DelegationState) Validate() error {
	if !uniqueIDs(d.Targets) || !uniqueIDs(d.DocumentReferences) || !uniqueIDs(d.AssetReferences) {
		return ErrInvalid
	}
	switch d.Kind {
	case "reply", "extraction":
		if d.Action != d.Kind || d.Mode != "" || len(d.Targets) != 2 || len(d.DocumentReferences) != 0 || len(d.AssetReferences) != 0 || d.ReplacementAssetID != "" || d.AllowPublicReplacement {
			return ErrInvalid
		}
	case "document":
		switch d.Action {
		case "edit":
			if d.Mode != "edit" && d.Mode != "proposal" && d.Mode != "publish" {
				return ErrInvalid
			}
			if d.Mode == "proposal" && len(d.Targets) == 0 {
				return ErrInvalid
			}
		case "metadata":
			if len(d.Targets) == 0 || d.Mode != "edit" {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		if d.AllowPublicReplacement || d.ReplacementAssetID != "" {
			return ErrInvalid
		}
	case "attachment":
		switch d.Action {
		case "generate":
			if len(d.Targets) != 0 {
				return ErrInvalid
			}
		case "rename", "replace", "public", "private", "delete":
			if len(d.Targets) == 0 {
				return ErrInvalid
			}
		default:
			return ErrInvalid
		}
		if d.Mode != "" {
			return ErrInvalid
		}
		if d.Action == "replace" {
			if !identifier.MatchString(d.ReplacementAssetID) {
				return ErrInvalid
			}
		} else if d.ReplacementAssetID != "" || d.AllowPublicReplacement {
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}
func cloneDelegation(d DelegationState) DelegationState {
	d.Targets = append([]string(nil), d.Targets...)
	d.DocumentReferences = append([]string(nil), d.DocumentReferences...)
	d.AssetReferences = append([]string(nil), d.AssetReferences...)
	return d
}
func NewTask(s TaskState) (Task, error) {
	if !identifier.MatchString(s.ID) || !identifier.MatchString(s.OrganizationID) || !identifier.MatchString(s.InitiatorID) || !identifier.MatchString(s.AgentID) || !validText(s.Title, 200, true) || !validText(s.Instruction, 8000, true) || s.CreatedAt.IsZero() {
		return Task{}, ErrInvalid
	}
	if (s.SourceGroupID != "" || s.SourceMessageID != "") && (!identifier.MatchString(s.SourceGroupID) || !identifier.MatchString(s.SourceMessageID) || (s.Delegation.Kind == "reply" || s.Delegation.Kind == "extraction")) {
		return Task{}, ErrInvalid
	}
	if e := s.Delegation.Validate(); e != nil {
		return Task{}, e
	}
	s.Delegation = cloneDelegation(s.Delegation)
	s.CreatedAt = s.CreatedAt.UTC()
	return Task{state: s}, nil
}
func (t Task) Snapshot() TaskState {
	s := t.state
	s.Delegation = cloneDelegation(s.Delegation)
	return s
}

// Allows checks only the explicit delegation; current business permissions remain mandatory.
// Allows 仅检查明确委托范围；当前业务权限仍须由消费方复核。
func (t Task) Allows(kind, action, target string) bool {
	d := t.state.Delegation
	if kind != d.Kind {
		return false
	}
	if kind == "document" {
		if action == "publish" {
			if d.Action != "edit" || d.Mode != "publish" {
				return false
			}
		} else if action == "proposal" {
			if d.Mode != "proposal" {
				return false
			}
		} else if action != d.Action || d.Mode == "proposal" {
			return false
		}
	} else if action != d.Action {
		return false
	}
	if len(d.Targets) == 0 {
		return target == ""
	}
	for _, id := range d.Targets {
		if id == target {
			return true
		}
	}
	return false
}
