// Package domain owns private group membership and immutable conversation facts.
// Package domain 管理私群成员资格与不可变会话事实。
package domain

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

var (
	ErrInvalid   = errors.New("invalid collaboration request")
	ErrForbidden = errors.New("collaboration access denied")
	ErrNotFound  = errors.New("conversation resource not found")
	ErrConflict  = errors.New("conversation version changed")
)
var identifier = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func text(s string, max int, required bool) bool {
	return utf8.ValidString(s) && utf8.RuneCountInString(s) <= max && (!required || strings.TrimSpace(s) != "")
}
func plain(s string, max int) bool {
	return text(s, max, true) && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

type Participant struct{ ID, Kind string }
type GroupState struct {
	ID, OrganizationID, OwnerID, Name, Avatar, Announcement string
	Participants                                            []Participant
	Version                                                 int64
}
type Group struct{ state GroupState }

func participants(values []Participant, owner string) ([]Participant, error) {
	if len(values) < 1 || len(values) > 100 {
		return nil, ErrInvalid
	}
	out := append([]Participant(nil), values...)
	seen := map[string]bool{}
	ownerPresent := false
	for _, p := range out {
		if !identifier.MatchString(p.ID) || (p.Kind != "human" && p.Kind != "agent") || seen[p.ID] {
			return nil, ErrInvalid
		}
		seen[p.ID] = true
		ownerPresent = ownerPresent || (p.ID == owner && p.Kind == "human")
	}
	if !ownerPresent {
		return nil, ErrInvalid
	}
	return out, nil
}
func RestoreGroup(s GroupState) (Group, error) {
	if !identifier.MatchString(s.ID) || !identifier.MatchString(s.OrganizationID) || !identifier.MatchString(s.OwnerID) || !plain(s.Name, 100) || !text(s.Avatar, 16, false) || !text(s.Announcement, 2000, false) || s.Version < 1 {
		return Group{}, ErrInvalid
	}
	p, e := participants(s.Participants, s.OwnerID)
	if e != nil {
		return Group{}, e
	}
	s.Participants = p
	return Group{state: s}, nil
}
func NewGroup(s GroupState) (Group, error) { s.Version = 1; return RestoreGroup(s) }
func (g Group) Snapshot() GroupState {
	s := g.state
	s.Participants = append([]Participant(nil), s.Participants...)
	return s
}
func (g Group) HasHuman(id string) bool { return g.has(id, "human") }
func (g Group) HasAgent(id string) bool { return g.has(id, "agent") }
func (g Group) has(id, kind string) bool {
	for _, p := range g.state.Participants {
		if p.ID == id && p.Kind == kind {
			return true
		}
	}
	return false
}

// CanRead intentionally has no administrator bypass; current organization eligibility is checked by the application.
// CanRead 刻意不提供管理员旁路；当前组织有效性由应用层复核。
func (g Group) CanRead(actor string) bool { return g.HasHuman(actor) }
func (g Group) CanManageMetadata(actor string, administrator bool) bool {
	return g.HasHuman(actor) && (actor == g.state.OwnerID || administrator)
}
func (g *Group) version(expected int64) error {
	if expected != g.state.Version || g.state.Version >= 9223372036854775806 {
		return ErrConflict
	}
	return nil
}
func (g *Group) ChangeMetadata(actor string, administrator bool, expected int64, name, avatar, announcement string) error {
	if !g.CanManageMetadata(actor, administrator) {
		return ErrForbidden
	}
	if e := g.version(expected); e != nil {
		return e
	}
	if !plain(name, 100) || !text(avatar, 16, false) || !text(announcement, 2000, false) {
		return ErrInvalid
	}
	g.state.Name = name
	g.state.Avatar = avatar
	g.state.Announcement = announcement
	g.state.Version++
	return nil
}

// ReplaceParticipants keeps read-access grants under the group's human owner rather than an unrelated administrator.
// ReplaceParticipants 将阅览授权交由群的人类群主，而非无关管理员。
func (g *Group) ReplaceParticipants(actor string, expected int64, values []Participant) error {
	if actor != g.state.OwnerID {
		return ErrForbidden
	}
	if e := g.version(expected); e != nil {
		return e
	}
	p, e := participants(values, g.state.OwnerID)
	if e != nil {
		return e
	}
	g.state.Participants = p
	g.state.Version++
	return nil
}
func (g *Group) TransferOwnership(actor string, expected int64, next string) error {
	if actor != g.state.OwnerID {
		return ErrForbidden
	}
	if e := g.version(expected); e != nil {
		return e
	}
	if !g.HasHuman(next) || next == actor {
		return ErrInvalid
	}
	g.state.OwnerID = next
	g.state.Version++
	return nil
}
