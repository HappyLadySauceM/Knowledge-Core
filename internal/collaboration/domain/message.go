package domain

import (
	"sort"
	"strings"
	"time"
)

type ReferenceState struct {
	Kind, ID string
	Revision int64
}
type MessageState struct {
	ID, OrganizationID, GroupID, AuthorID, AuthorKind, Body, ReplyToID, RunID string
	Sequence                                                                  int64
	CreatedAt                                                                 time.Time
	References                                                                []ReferenceState
	Mentions                                                                  []Participant
	SourceGroups                                                              []string
}
type Message struct{ state MessageState }

func copyMessage(s MessageState) MessageState {
	s.References = append([]ReferenceState(nil), s.References...)
	s.Mentions = append([]Participant(nil), s.Mentions...)
	s.SourceGroups = append([]string(nil), s.SourceGroups...)
	return s
}
func provenance(groups []string, required string) ([]string, error) {
	if len(groups) > 32 {
		return nil, ErrInvalid
	}
	seen := map[string]bool{}
	for _, id := range groups {
		if !identifier.MatchString(id) {
			return nil, ErrInvalid
		}
		seen[id] = true
	}
	if !seen[required] || len(seen) > 16 {
		return nil, ErrInvalid
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out, nil
}
func RestoreMessage(s MessageState) (Message, error) {
	if !identifier.MatchString(s.ID) || !identifier.MatchString(s.OrganizationID) || !identifier.MatchString(s.GroupID) || !identifier.MatchString(s.AuthorID) || s.Sequence < 1 || s.CreatedAt.IsZero() || (s.ReplyToID != "" && !identifier.MatchString(s.ReplyToID)) || (s.RunID != "" && !identifier.MatchString(s.RunID)) || len(s.References) > 10 || len(s.Mentions) > 20 {
		return Message{}, ErrInvalid
	}
	switch s.AuthorKind {
	case "human":
		if s.RunID != "" || !text(s.Body, 8000, false) {
			return Message{}, ErrInvalid
		}
	case "agent":
		if s.RunID == "" || len(s.Body) > 512<<10 || !text(s.Body, 512<<10, true) || len(s.Mentions) != 0 {
			return Message{}, ErrInvalid
		}
	default:
		return Message{}, ErrInvalid
	}
	if strings.TrimSpace(s.Body) == "" && len(s.References) == 0 {
		return Message{}, ErrInvalid
	}
	seen := map[string]bool{}
	for _, r := range s.References {
		if !identifier.MatchString(r.ID) || (r.Kind != "document" && r.Kind != "file") || (r.Kind == "document" && r.Revision < 1) || (r.Kind == "file" && r.Revision != 0) {
			return Message{}, ErrInvalid
		}
		key := r.Kind + ":" + r.ID
		if seen[key] {
			return Message{}, ErrInvalid
		}
		seen[key] = true
	}
	seen = map[string]bool{}
	for _, p := range s.Mentions {
		if !identifier.MatchString(p.ID) || (p.Kind != "human" && p.Kind != "agent") || seen[p.ID] {
			return Message{}, ErrInvalid
		}
		seen[p.ID] = true
	}
	groups, e := provenance(s.SourceGroups, s.GroupID)
	if e != nil {
		return Message{}, e
	}
	s.SourceGroups = groups
	s.CreatedAt = s.CreatedAt.UTC()
	return Message{state: copyMessage(s)}, nil
}
func newMessage(g Group, s MessageState) (Message, error) {
	group := g.Snapshot()
	if s.GroupID != group.ID || s.OrganizationID != group.OrganizationID {
		return Message{}, ErrInvalid
	}
	for _, p := range s.Mentions {
		if !g.has(p.ID, p.Kind) {
			return Message{}, ErrForbidden
		}
	}
	s.SourceGroups = append(append([]string(nil), s.SourceGroups...), s.GroupID)
	return RestoreMessage(s)
}
func NewHumanMessage(g Group, s MessageState) (Message, error) {
	if !g.HasHuman(s.AuthorID) {
		return Message{}, ErrForbidden
	}
	s.AuthorKind = "human"
	if s.RunID != "" {
		return Message{}, ErrInvalid
	}
	return newMessage(g, s)
}

// NewAgentMessage never propagates Agent mentions, preventing reply-to-reply execution loops.
// NewAgentMessage 不传播 Agent 提及，防止回复触发新的回复循环。
func NewAgentMessage(g Group, s MessageState, initiator string) (Message, error) {
	if !g.HasHuman(initiator) || !g.HasAgent(s.AuthorID) {
		return Message{}, ErrForbidden
	}
	if len(s.Mentions) != 0 {
		return Message{}, ErrInvalid
	}
	s.AuthorKind = "agent"
	return newMessage(g, s)
}
func (m Message) Snapshot() MessageState { return copyMessage(m.state) }
