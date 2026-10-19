package domain

import (
	"errors"
	"testing"
	"time"
)

const (
	groupID    = "11111111-1111-4111-8111-111111111111"
	orgID      = "22222222-2222-4222-8222-222222222222"
	ownerID    = "33333333-3333-4333-8333-333333333333"
	humanID    = "44444444-4444-4444-8444-444444444444"
	agentID    = "55555555-5555-4555-8555-555555555555"
	outsiderID = "66666666-6666-4666-8666-666666666666"
	messageID  = "77777777-7777-4777-8777-777777777777"
)

func testGroup(t *testing.T) Group {
	t.Helper()
	g, e := NewGroup(GroupState{ID: groupID, OrganizationID: orgID, OwnerID: ownerID, Name: "私密讨论", Participants: []Participant{{ownerID, "human"}, {humanID, "human"}, {agentID, "agent"}}})
	if e != nil {
		t.Fatal(e)
	}
	return g
}
func TestGroupReadershipDoesNotFollowOrganizationRole(t *testing.T) {
	g := testGroup(t)
	if g.CanRead(outsiderID) || g.CanRead(agentID) || g.CanManageMetadata(outsiderID, true) {
		t.Fatal("administrator or Agent bypassed human group membership")
	}
	if !g.CanRead(humanID) || g.CanManageMetadata(humanID, false) || !g.CanManageMetadata(humanID, true) {
		t.Fatal("group metadata policy")
	}
	if e := g.ReplaceParticipants(humanID, 1, []Participant{{ownerID, "human"}, {outsiderID, "human"}}); !errors.Is(e, ErrForbidden) {
		t.Fatal("non-owner granted readership", e)
	}
	before := g.Snapshot()
	if e := g.ChangeMetadata(ownerID, false, 2, "Changed", "", ""); !errors.Is(e, ErrConflict) || g.Snapshot().Name != before.Name {
		t.Fatal("stale metadata changed state", e)
	}
	if e := g.TransferOwnership(ownerID, 1, agentID); !errors.Is(e, ErrInvalid) {
		t.Fatal("Agent became owner", e)
	}
	if e := g.TransferOwnership(ownerID, 1, humanID); e != nil {
		t.Fatal(e)
	}
	if e := g.ReplaceParticipants(ownerID, 2, before.Participants); !errors.Is(e, ErrForbidden) {
		t.Fatal("previous owner retained authority", e)
	}
	if e := g.ReplaceParticipants(humanID, 2, []Participant{{humanID, "human"}, {agentID, "agent"}}); e != nil {
		t.Fatal(e)
	}
	if g.CanRead(ownerID) {
		t.Fatal("removed owner still reads")
	}
}
func TestGroupSnapshotsAndParticipantValidation(t *testing.T) {
	g := testGroup(t)
	s := g.Snapshot()
	s.Participants[0].ID = outsiderID
	if !g.CanRead(ownerID) || g.CanRead(outsiderID) {
		t.Fatal("snapshot alias")
	}
	for _, p := range [][]Participant{{{ownerID, "agent"}}, {{ownerID, "human"}, {ownerID, "agent"}}, {{ownerID, "human"}, {agentID, "owner"}}} {
		s = g.Snapshot()
		s.Participants = p
		if _, e := RestoreGroup(s); !errors.Is(e, ErrInvalid) {
			t.Fatal("invalid participant accepted", e)
		}
	}
}
func humanMessage() MessageState {
	return MessageState{ID: messageID, OrganizationID: orgID, GroupID: groupID, AuthorID: ownerID, Body: "讨论，不触发隐式任务", Sequence: 1, CreatedAt: time.Now().In(time.FixedZone("plus8", 8*3600)), References: []ReferenceState{{Kind: "document", ID: messageID, Revision: 1}}, Mentions: []Participant{{agentID, "agent"}}}
}
func TestMessagesPinReferencesAndPreservePrivateSources(t *testing.T) {
	g := testGroup(t)
	s := humanMessage()
	s.SourceGroups = []string{outsiderID}
	m, e := NewHumanMessage(g, s)
	if e != nil {
		t.Fatal(e)
	}
	s.References[0].Revision = 9
	v := m.Snapshot()
	if v.AuthorKind != "human" || len(v.SourceGroups) != 2 || v.CreatedAt.Location() != time.UTC || v.References[0].Revision != 1 {
		t.Fatal("message did not detach or pin facts", v)
	}
	v.SourceGroups[0] = messageID
	v.Mentions[0].ID = ownerID
	v.References[0].ID = outsiderID
	if m.Snapshot().References[0].ID != messageID || m.Snapshot().Mentions[0].ID != agentID {
		t.Fatal("message snapshot alias")
	}
	v = m.Snapshot()
	v.SourceGroups = []string{outsiderID}
	if _, e = RestoreMessage(v); !errors.Is(e, ErrInvalid) {
		t.Fatal("own group provenance removed", e)
	}
	s = humanMessage()
	s.AuthorID = outsiderID
	if _, e = NewHumanMessage(g, s); !errors.Is(e, ErrForbidden) {
		t.Fatal("outsider sent message", e)
	}
	s = humanMessage()
	s.References[0].Revision = 0
	if _, e = NewHumanMessage(g, s); !errors.Is(e, ErrInvalid) {
		t.Fatal("unversioned document reference", e)
	}
}
func TestAgentReplyRequiresCurrentHumanAndCannotMentionAgents(t *testing.T) {
	g := testGroup(t)
	s := humanMessage()
	s.AuthorID = agentID
	s.RunID = outsiderID
	s.Mentions = nil
	if _, e := NewAgentMessage(g, s, ownerID); e != nil {
		t.Fatal(e)
	}
	if _, e := NewAgentMessage(g, s, outsiderID); !errors.Is(e, ErrForbidden) {
		t.Fatal("reply without original human access", e)
	}
	s.Mentions = []Participant{{agentID, "agent"}}
	if _, e := NewAgentMessage(g, s, ownerID); !errors.Is(e, ErrInvalid) {
		t.Fatal("Agent self-reply loop admitted", e)
	}
	s = humanMessage()
	s.AuthorID = agentID
	if _, e := NewHumanMessage(g, s); !errors.Is(e, ErrForbidden) {
		t.Fatal("Agent impersonated human", e)
	}
}
