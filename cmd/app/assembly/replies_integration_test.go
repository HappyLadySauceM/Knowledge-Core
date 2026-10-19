package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	collab "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	bytes "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestReplyRunsActualEinoWithPinnedReadOnlyContextAndSharedCapacity(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			doc, e := docs.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Reference", Slug: "reply-reference", Body: "pinned-before", Visibility: "organization"})
			if e != nil {
				t.Fatal(e)
			}
			var calls atomic.Int32
			var hold atomic.Bool
			gates := make(chan chan struct{}, 4)
			entered := make(chan struct{}, 1)
			release := make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if hold.Load() {
					gate := <-gates
					select {
					case entered <- struct{}{}:
					default:
					}
					select {
					case <-gate:
					case <-r.Context().Done():
						return
					}
				}
				var b map[string]any
				if e := json.NewDecoder(r.Body).Decode(&b); e != nil {
					t.Error(e)
				}
				if tools, ok := b["tools"].([]any); ok && len(tools) > 0 {
					t.Error("reply gained model tools", tools)
				}
				encoded, _ := json.Marshal(b)
				if !strings.Contains(string(encoded), "pinned-before") || strings.Contains(string(encoded), "changed-after-send") {
					t.Error("context not pinned", string(encoded))
				}
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"真实受控回复"}}]}`)
			}))
			defer func() { unblock(); server.Close() }()
			keys, _ := infra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := infra.NewPolicy([]string{server.URL})
			models := infra.NewModels(policy)
			aw := assembly.NewAgentWork(f.db, nil)
			agents := agent.New(aw, keys, models, policy)
			conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "reply", Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Responder", Prompt: "Only reply; literal {text}", ConnectionID: conn.ID, Model: "m", Enabled: true})
			if e != nil {
				t.Fatal(e)
			}
			newHuman := func(email string, role orgdomain.Role) string {
				account := f.account(t, email)
				id := string(account.Snapshot().ID)
				m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), id, role)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
					t.Fatal(e)
				}
				return id
			}
			reader := newHuman("reply-reader@example.com", orgdomain.RoleMember)
			outsider := newHuman("reply-admin@example.com", orgdomain.RoleAdmin)
			conversations := chat.New(assembly.NewCollaborationWork(f.db, nil, 2))
			g, e := conversations.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Private", Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}, {ID: a.ID, Kind: "agent"}}})
			if e != nil {
				t.Fatal(e)
			}
			g, e = conversations.SetGroupReferences(f.ctx, chat.GroupReferencesCommand{OrganizationID: org, ActorID: owner, GroupID: g.ID, ExpectedVersion: g.Version, References: []chat.Reference{{Kind: "document", ID: doc.ID, Revision: 1}}})
			if e != nil {
				t.Fatal(e)
			}
			command := chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: g.ID, Body: "Answer my pinned reference", Mentions: []chat.Participant{{ID: a.ID, Kind: "agent"}}}
			m, e := conversations.Send(f.ctx, command)
			if e != nil || len(m.ReplyRunIDs) != 1 {
				t.Fatal("atomic reply admission", m, e)
			}
			if _, e = docs.Revise(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, ID: doc.ID, ExpectedRevision: 1, Title: doc.Title, Slug: doc.Slug, Body: "changed-after-send", Visibility: "organization"}); e != nil {
				t.Fatal(e)
			}
			blobs, e := bytes.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			ml := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			stager, _ := media.New(assembly.NewMediaWork(f.db, nil), blobs, ml)
			worker, e := execution.New(assembly.NewExecutionWork(f.db, nil, blobs, ml), infra.NewRuntime(aw, keys, models), stager, execution.Limits{Concurrency: 2, Capacity: 2, Lease: 3 * time.Second, Timeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = worker.GetRun(f.ctx, execution.Query{ActorID: reader, OrganizationID: org, ID: m.ReplyRunIDs[0]}); e != nil {
				t.Fatal("group reader cannot observe reply", e)
			}
			if _, e = worker.Cancel(f.ctx, execution.Query{ActorID: reader, OrganizationID: org, ID: m.ReplyRunIDs[0]}); !errors.Is(e, execution.ErrForbidden) {
				t.Fatal("group reader controlled another human reply", e)
			}
			if _, e = worker.GetRun(f.ctx, execution.Query{ActorID: outsider, OrganizationID: org, ID: m.ReplyRunIDs[0]}); e == nil {
				t.Fatal("administrator bypassed private group")
			}
			if ran, e := worker.ProcessOne(context.Background(), "reply-worker"); !ran || e != nil {
				t.Fatal(ran, e)
			}
			state, e := worker.GetRun(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: m.ReplyRunIDs[0]})
			if e != nil || state.Status != "succeeded" {
				t.Fatal("reply state", state.Status, state.Failure, e)
			}
			rows, e := conversations.Messages(f.ctx, chat.Query{ActorID: owner, OrganizationID: org, GroupID: g.ID, Limit: 50})
			if e != nil || len(rows) != 2 || rows[1].AuthorKind != "agent" || rows[1].AuthorID != a.ID || rows[1].ReplyToID != m.ID || rows[1].RunID != state.ID {
				t.Fatal("committed reply", rows, e)
			}
			if calls.Load() != 1 {
				t.Fatal("reply loop", calls.Load())
			}
			window, e := conversations.CaptureWindow(f.ctx, collab.WindowRequest{OrganizationID: org, ActorID: owner, GroupID: g.ID})
			if e != nil || len(window.Messages) != 1 || window.Messages[0].ID != m.ID || !window.HeadAt.Equal(rows[0].CreatedAt) || window.HeadSequence != rows[0].Sequence {
				t.Fatal("Agent reply reset the human extraction window", window, e)
			}
			if e = conversations.CheckWindow(f.ctx, window, owner); e != nil {
				t.Fatal("fixed human range rejected", e)
			}
			tasks, e := worker.List(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, Limit: 50})
			if e != nil || len(tasks) != 0 {
				t.Fatal("reply leaked into business task list", tasks, e)
			}
			// A queued cancellation never produces a reply, while capacity rejection rolls back the human message too.
			// 排队取消不产生回复；容量不足时连人类消息也整体回滚。
			first, e := conversations.Send(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = conversations.Send(f.ctx, command); e != nil {
				t.Fatal(e)
			}
			if _, e = conversations.Send(f.ctx, command); e == nil {
				t.Fatal("reply bypassed shared capacity")
			}
			if _, e = worker.Cancel(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: first.ReplyRunIDs[0]}); e != nil {
				t.Fatal(e)
			}
			var n int64
			if e = f.db.Table("collaboration_messages").Where("group_id = ?", g.ID).Count(&n).Error; e != nil || n != 4 {
				t.Fatal("failed admission left partial message", n, e)
			}
			g, e = conversations.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: g.ID, ExpectedVersion: g.Version, Name: g.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e := worker.ProcessOne(f.ctx, "revoked-reply"); e != nil {
				t.Fatal(e)
			}
			if calls.Load() != 1 {
				t.Fatal("removed Agent still ran")
			}
			var blocked int64
			if e = f.db.Table("execution_runs").Where("status = ?", "blocked").Count(&blocked).Error; e != nil || blocked != 1 {
				t.Fatal("revoked reply not blocked", blocked, e)
			}
			g, e = conversations.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: g.ID, ExpectedVersion: g.Version, Name: g.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: a.ID, Kind: "agent"}}})
			if e != nil {
				t.Fatal(e)
			}
			hold.Store(true)
			gates <- release
			late, e := conversations.Send(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			finished := make(chan error, 1)
			go func() { _, e := worker.ProcessOne(f.ctx, "late-reply"); finished <- e }()
			select {
			case <-entered:
			case <-time.After(5 * time.Second):
				t.Fatal("reply model did not start")
			}
			if _, e = worker.Cancel(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: late.ReplyRunIDs[0]}); e != nil {
				t.Fatal(e)
			}
			unblock()
			select {
			case e = <-finished:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("canceled worker did not finish")
			}
			var agentsPosted int64
			if e = f.db.Table("collaboration_messages").Where("group_id = ? AND run_id <> ''", g.ID).Count(&agentsPosted).Error; e != nil || agentsPosted != 1 {
				t.Fatal("late canceled worker posted a message", agentsPosted, e)
			}
			// Revocation while the real HTTP model call is in flight must also fence the final message.
			// 真实 HTTP 模型请求在途时撤权，也必须阻断最终消息提交。
			for _, reason := range []string{"disabled-agent", "removed-human"} {
				if reason == "removed-human" {
					a, e = agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedVersion: a.Version, Name: a.Name, Prompt: a.Prompt, ConnectionID: a.ConnectionID, Model: a.Model, Enabled: true})
					if e != nil {
						t.Fatal(e)
					}
					g, e = conversations.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: g.ID, ExpectedVersion: g.Version, Name: g.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}, {ID: a.ID, Kind: "agent"}}})
					if e != nil {
						t.Fatal(e)
					}
					command.ActorID = reader
				}
				gate := make(chan struct{})
				gates <- gate
				pending, e := conversations.Send(f.ctx, command)
				if e != nil {
					t.Fatal(e)
				}
				done := make(chan error, 1)
				go func() { _, e := worker.ProcessOne(f.ctx, reason); done <- e }()
				select {
				case <-entered:
				case <-time.After(5 * time.Second):
					close(gate)
					t.Fatal("revocation model did not start", reason)
				}
				if reason == "disabled-agent" {
					a, e = agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, ID: a.ID, ExpectedVersion: a.Version, Name: a.Name, Prompt: a.Prompt, ConnectionID: a.ConnectionID, Model: a.Model, Enabled: false})
				} else {
					g, e = conversations.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: g.ID, ExpectedVersion: g.Version, Name: g.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: a.ID, Kind: "agent"}}})
				}
				close(gate)
				if e != nil {
					t.Fatal(e)
				}
				select {
				case e = <-done:
					if e != nil {
						t.Fatal(e)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("revoked worker did not finish", reason)
				}
				var status string
				if e = f.db.Table("execution_runs").Select("status").Where("id = ?", pending.ReplyRunIDs[0]).Scan(&status).Error; e != nil || status != "blocked" {
					t.Fatal("in-flight revocation not blocked", reason, status, e)
				}
				if e = f.db.Table("collaboration_messages").Where("group_id = ? AND run_id <> ''", g.ID).Count(&agentsPosted).Error; e != nil || agentsPosted != 1 {
					t.Fatal("revoked in-flight reply committed", reason, agentsPosted, e)
				}
			}

		})
	}
}
