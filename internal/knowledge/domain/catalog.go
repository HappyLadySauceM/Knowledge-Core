package domain

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	ErrInvalid     = errors.New("invalid knowledge input")
	ErrForbidden   = errors.New("knowledge maintenance is not permitted")
	ErrConflict    = errors.New("knowledge base or decision version changed")
	ErrNotFound    = errors.New("knowledge resource not found")
	ErrUnavailable = errors.New("knowledge service unavailable")
)
var identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,79}$`)

func validID(value string) bool { return identifier.MatchString(value) }
func text(value string, maximum int) bool {
	return utf8.ValidString(value) && strings.TrimSpace(value) != "" && utf8.RuneCountInString(value) <= maximum
}
func uniqueIDs(values []string, maximum int, required bool) ([]string, error) {
	if len(values) > maximum || (required && len(values) == 0) {
		return nil, ErrInvalid
	}
	result := slices.Clone(values)
	slices.Sort(result)
	for i, v := range result {
		if !validID(v) || (i > 0 && v == result[i-1]) {
			return nil, ErrInvalid
		}
	}
	return result, nil
}

type DomainState struct {
	ID, OrganizationID, Name, Description, Policy string
	Aliases, Maintainers                          []string
	Archived                                      bool
	Version                                       int64
}
type Domain struct{ state DomainState }

func domainState(s DomainState) (DomainState, error) {
	if !validID(s.ID) || !validID(s.OrganizationID) || !text(s.Name, 100) || !text(s.Description, 2000) || s.Version < 1 || len(s.Aliases) > 20 {
		return DomainState{}, ErrInvalid
	}
	switch s.Policy {
	case "review", "knowledge", "automatic":
	default:
		return DomainState{}, ErrInvalid
	}
	s.Name = strings.TrimSpace(s.Name)
	s.Description = strings.TrimSpace(s.Description)
	keys := map[string]bool{strings.ToLower(s.Name): true}
	s.Aliases = slices.Clone(s.Aliases)
	for i, a := range s.Aliases {
		a = strings.TrimSpace(a)
		key := strings.ToLower(a)
		if !text(a, 100) || keys[key] {
			return DomainState{}, ErrInvalid
		}
		keys[key] = true
		s.Aliases[i] = a
	}
	var e error
	s.Maintainers, e = uniqueIDs(s.Maintainers, 100, true)
	return s, e
}
func NewDomain(s DomainState) (Domain, error) {
	s.Version = 1
	if s.Policy == "" {
		s.Policy = "review"
	}
	return RestoreDomain(s)
}
func RestoreDomain(s DomainState) (Domain, error) { s, e := domainState(s); return Domain{state: s}, e }
func (d Domain) Snapshot() DomainState {
	s := d.state
	s.Aliases = slices.Clone(s.Aliases)
	s.Maintainers = slices.Clone(s.Maintainers)
	return s
}
func (d Domain) CanMaintain(actor, role string) bool {
	return validID(actor) && (role == "owner" || role == "admin" || slices.Contains(d.state.Maintainers, actor))
}
func (d *Domain) Change(expected int64, next DomainState) error {
	if expected != d.state.Version {
		return ErrConflict
	}
	if next.ID != d.state.ID || next.OrganizationID != d.state.OrganizationID {
		return ErrInvalid
	}
	next.Version = d.state.Version + 1
	s, e := domainState(next)
	if e != nil {
		return e
	}
	d.state = s
	return nil
}

// Match compares stable domain names and explicit aliases, never model confidence.
// Match 仅比较稳定领域名称及显式别名，不使用模型置信度。
func (d Domain) Match(value string) bool {
	if d.state.Archived {
		return false
	}
	value = strings.ToLower(strings.TrimSpace(value))
	if value == strings.ToLower(d.state.Name) {
		return true
	}
	for _, alias := range d.state.Aliases {
		if value == strings.ToLower(alias) {
			return true
		}
	}
	return false
}
