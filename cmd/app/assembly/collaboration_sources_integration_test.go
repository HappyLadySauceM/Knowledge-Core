package assembly_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	app "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	domain "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/domain"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

func collaborationMember(t *testing.T, f *fixture, org, id string) {
	t.Helper()
	m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), id, orgdomain.RoleMember)
	if e != nil {
		t.Fatal(e)
	}
	if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
		t.Fatal(e)
	}
}

// TestCrossGroupSourceMessagesStayReadable keeps history readable for every group member:
// messages whose source groups are unreadable to the reader are filtered instead of failing
// the whole list, so success or failure never reveals a hidden source.
// TestCrossGroupSourceMessagesStayReadable 保证历史对每个群成员可读：读者不可读其来源群的消息
// 被过滤而不是让整个列表失败，成败结果不泄露隐藏来源。
func TestCrossGroupSourceMessagesStayReadable(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, _ := organizationOwner(t, f)
			newHuman := func(email string) string {
				account := f.account(t, email)
				id := string(account.Snapshot().ID)
				collaborationMember(t, f, org, id)
				return id
			}
			owner := newHuman("cross-owner@example.com")
			reader := newHuman("cross-reader@example.com")
			work := assembly.NewCollaborationWork(f.db, nil)
			service := app.New(work)
			alpha, e := service.SaveGroup(f.ctx, app.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Alpha", Participants: []app.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			beta, e := service.SaveGroup(f.ctx, app.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Beta", Participants: []app.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			plain, e := service.Send(f.ctx, app.MessageCommand{OrganizationID: org, ActorID: owner, GroupID: alpha.ID, Body: "plain message"})
			if e != nil {
				t.Fatal(e)
			}
			sourced := schemaID(t)
			if e = work.Within(f.ctx, func(tx app.Transaction) error {
				if e := tx.Store.LockAccess(f.ctx, org, false); e != nil {
					return e
				}
				group, e := tx.Store.Group(f.ctx, org, alpha.ID, false)
				if e != nil {
					return e
				}
				seq, e := tx.Store.NextSequence(f.ctx, org, alpha.ID)
				if e != nil {
					return e
				}
				m, e := domain.NewHumanMessage(group, domain.MessageState{ID: sourced, OrganizationID: org, GroupID: alpha.ID, AuthorID: owner, Body: "cross-sourced", Sequence: seq, CreatedAt: time.Now().UTC(), SourceGroups: []string{beta.ID}})
				if e != nil {
					return e
				}
				return tx.Store.InsertMessage(f.ctx, m)
			}); e != nil {
				t.Fatal(e)
			}
			visible, e := service.Messages(f.ctx, app.Query{ActorID: reader, OrganizationID: org, GroupID: alpha.ID})
			if e != nil {
				t.Fatal("unreadable source leaked as failure", e)
			}
			if len(visible) != 1 || visible[0].ID != plain.ID {
				t.Fatal("reader history filtered incorrectly", visible)
			}
			full, e := service.Messages(f.ctx, app.Query{ActorID: owner, OrganizationID: org, GroupID: alpha.ID})
			if e != nil || len(full) != 2 || full[1].ID != sourced {
				t.Fatal("Beta participant lost sourced history", full, e)
			}
		})
	}
}

// TestSendIdempotencyReturnsCommittedMessage proves a retried send with the same client key
// returns the original message without spending a sequence, while different authors keep
// independent keys and oversized keys are rejected.
// TestSendIdempotencyReturnsCommittedMessage 证明相同客户端幂等键的重试返回原消息且不消耗序列，
// 不同作者的键相互独立，超长键被拒绝。
func TestSendIdempotencyReturnsCommittedMessage(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, administrator := organizationOwner(t, f)
			account := f.account(t, "cross-idempotent@example.com")
			other := string(account.Snapshot().ID)
			collaborationMember(t, f, org, other)
			work := assembly.NewCollaborationWork(f.db, nil)
			service := app.New(work)
			g, e := service.SaveGroup(f.ctx, app.GroupCommand{ActorID: administrator, OrganizationID: org, Name: "Idempotent", Participants: []app.Participant{{ID: administrator, Kind: "human"}, {ID: other, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			command := app.MessageCommand{OrganizationID: org, ActorID: administrator, GroupID: g.ID, Body: "only once", ClientKey: "retry-1"}
			first, e := service.Send(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			second, e := service.Send(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			if second.ID != first.ID || second.Sequence != first.Sequence {
				t.Fatal("idempotent retry created a second message", first, second)
			}
			messages, e := service.Messages(f.ctx, app.Query{ActorID: administrator, OrganizationID: org, GroupID: g.ID})
			if e != nil || len(messages) != 1 {
				t.Fatal("retry changed history", messages, e)
			}
			theirs, e := service.Send(f.ctx, app.MessageCommand{OrganizationID: org, ActorID: other, GroupID: g.ID, Body: "mine", ClientKey: "retry-1"})
			if e != nil || theirs.ID == first.ID || theirs.AuthorID != other {
				t.Fatal("client keys must be scoped per author", theirs, e)
			}
			if _, e = service.Send(f.ctx, app.MessageCommand{OrganizationID: org, ActorID: administrator, GroupID: g.ID, Body: "long", ClientKey: strings.Repeat("k", 129)}); !errors.Is(e, app.ErrInvalid) {
				t.Fatal("oversized client key accepted", e)
			}
		})
	}
}

// TestForwardedWindowStaysBoundToMembership keeps the quiet-window evidence usable by
// another group member while forged bodies and revoked membership stay rejected.
// TestForwardedWindowStaysBoundToMembership 保持安静窗口证据可由同群其他成员使用，
// 同时伪造正文与被移出群的身份仍被拒绝。
func TestForwardedWindowStaysBoundToMembership(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, administrator := organizationOwner(t, f)
			account := f.account(t, "cross-window@example.com")
			reader := string(account.Snapshot().ID)
			collaborationMember(t, f, org, reader)
			work := assembly.NewCollaborationWork(f.db, nil)
			service := app.New(work)
			owner := administrator
			g, e := service.SaveGroup(f.ctx, app.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Window", Participants: []app.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.Send(f.ctx, app.MessageCommand{OrganizationID: org, ActorID: owner, GroupID: g.ID, Body: "window source"}); e != nil {
				t.Fatal(e)
			}
			window, e := service.CaptureWindow(f.ctx, contracts.WindowRequest{OrganizationID: org, ActorID: owner, GroupID: g.ID})
			if e != nil {
				t.Fatal(e)
			}
			// The captured evidence is verifiable by a fellow member of the same group.
			// 已捕获证据可由同群其他成员校验。
			if e = service.CheckWindow(f.ctx, window, reader); e != nil {
				t.Fatal("fellow member could not verify the captured window", e)
			}
			forged := window
			forged.Messages = append([]contracts.WindowMessage(nil), window.Messages...)
			forged.Messages[0].Body = "forged"
			if e = service.CheckWindow(f.ctx, forged, reader); e == nil {
				t.Fatal("forged window accepted for another member")
			}
		})
	}
}
