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
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	bytes "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSkillRuntimePinsVersionsPropagatesSourcesAndRevokesCurrentUse(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil))
			g, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Skill source", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			msg, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: g.ID, Body: "old-conclusion means explicit publication"})
			if e != nil {
				t.Fatal(e)
			}
			knows := knowledge.New(assembly.NewKnowledgeWork(f.db, nil))
			d, e := knows.SaveDomain(f.ctx, knowledge.DomainCommand{ActorID: owner, OrganizationID: org, Name: "Skill runtime", Description: "Fixed versions without authority expansion", Maintainers: []string{owner}})
			if e != nil {
				t.Fatal(e)
			}
			c, e := knows.CreateCandidate(f.ctx, knowledge.CandidateCommand{ActorID: owner, OrganizationID: org, DomainID: d.ID, Change: "new", Content: knowledge.Content{Conclusion: "old-conclusion", Evidence: "evidence", Scope: "publication", Example: "draft"}, SkillInstruction: "old-instruction; cannot grant publish", Sources: []knowledge.Source{{GroupID: g.ID, MessageIDs: []string{msg.ID}}}})
			if e != nil {
				t.Fatal(e)
			}
			c, e = knows.Approve(f.ctx, knowledge.ReviewCommand{ActorID: owner, OrganizationID: org, ID: c.ID, ExpectedVersion: c.Version, WithSkill: true})
			if e != nil {
				t.Fatal(e)
			}
			skill, e := knows.Skill(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: c.Applied.SkillID})
			if e != nil {
				t.Fatal(e)
			}
			var calls atomic.Int32
			var hold atomic.Bool
			entered := make(chan struct{}, 1)
			released := make(chan struct{})
			var releaseOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(released) }) }
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				if hold.CompareAndSwap(true, false) {
					entered <- struct{}{}
					select {
					case <-released:
					case <-r.Context().Done():
						return
					}
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprintf(w, `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"late-skill-write","type":"function","function":{"name":"write_document","arguments":%q}}]}}]}`, `{"title":"Late revoked Skill","slug":"late-revoked-skill","body":"must not commit"}`)
					return
				}
				raw, e := io.ReadAll(r.Body)
				if e != nil {
					t.Error(e)
				}
				if !strings.Contains(string(raw), "old-instruction") || !strings.Contains(string(raw), "old-conclusion") || strings.Contains(string(raw), "new-instruction") {
					t.Error("model lost fixed Skill/knowledge", string(raw))
				}
				var in struct {
					Messages []struct {
						Role string `json:"role"`
					}
				}
				if e = json.Unmarshal(raw, &in); e != nil {
					t.Error(e)
				}
				done := false
				for _, m := range in.Messages {
					done = done || m.Role == "tool"
				}
				w.Header().Set("Content-Type", "application/json")
				if !done {
					fmt.Fprintf(w, `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"skill-write","type":"function","function":{"name":"write_document","arguments":%q}}]}}]}`, `{"title":"From fixed Skill","slug":"from-fixed-skill","body":"derived from old-conclusion"}`)
				} else {
					fmt.Fprint(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"saved"}}]}`)
				}
			}))
			defer server.Close()
			defer release()
			keys, _ := infra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := infra.NewPolicy([]string{server.URL})
			models := infra.NewModels(policy)
			aw := assembly.NewAgentWork(f.db, nil)
			agents := agent.New(aw, keys, models, policy)
			conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "Skills", Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Skill writer", Prompt: "Only original delegation", ConnectionID: conn.ID, Model: "m", Enabled: true, SkillIDs: []string{skill.ID}})
			if e != nil {
				t.Fatal(e)
			}
			outsider := string(f.account(t, "skill-outsider@example.com").Snapshot().ID)
			outsiderMembership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), outsider, orgdomain.RoleAdmin)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, outsiderMembership); e != nil {
				t.Fatal(e)
			}
			listed, e := agents.Agents(f.ctx, agent.Query{ActorID: outsider, OrganizationID: org})
			if e != nil || len(listed) != 1 || len(listed[0].SkillIDs) != 0 {
				t.Fatal("private Skill IDs disclosed by Agent roster", listed, e)
			}
			if _, e = agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: outsider, OrganizationID: org, Name: "cannot read Skill", ConnectionID: conn.ID, Model: "m", Enabled: true, SkillIDs: []string{skill.ID}}); !errors.Is(e, agent.ErrForbidden) {
				t.Fatal("outsider selected private Skill", e)
			}
			blobs, e := bytes.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			ml := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			stager, _ := media.New(assembly.NewMediaWork(f.db, nil), blobs, ml)
			svc, e := execution.New(assembly.NewExecutionWork(f.db, nil, blobs, ml), infra.NewRuntime(aw, keys, models), stager, execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			command := execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Skill task", Instruction: "Create a private draft using the fixed Skill", Delegation: execution.Delegation{Kind: "document", Action: "edit", Mode: "edit"}}
			task, e := svc.Create(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = svc.GetRun(f.ctx, execution.Query{ActorID: outsider, OrganizationID: org, ID: task.Latest.ID}); e == nil {
				t.Fatal("private Skill run disclosed to outside admin")
			}
			if task.Latest.Snapshot.Skills == nil || task.Latest.Snapshot.Skills.Skills[0].Knowledge[0].Revision != 1 {
				t.Fatal("missing knowledge pin", task.Latest.Snapshot)
			}
			skill, e = knows.SaveSkill(f.ctx, knowledge.SkillCommand{ActorID: owner, OrganizationID: org, ID: skill.ID, DomainID: d.ID, Name: skill.Name, Description: skill.Description, Instruction: "new-instruction", ExpectedVersion: skill.Version, Knowledge: skill.Knowledge})
			if e != nil {
				t.Fatal(e)
			}
			if ran, e := svc.ProcessOne(context.Background(), "skill-worker"); e != nil || !ran {
				t.Fatal(ran, e)
			}
			result, e := svc.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
			if e != nil || result.Latest.Status != "succeeded" || calls.Load() != 2 {
				t.Fatal("real fixed Skill loop", result, e, calls.Load())
			}
			saved, e := content.New(assembly.NewContentWork(f.db, nil), nil).Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: result.Latest.Operations[0].TargetID})
			if e != nil || len(saved.SourceGroups) != 1 || saved.SourceGroups[0] != g.ID {
				t.Fatal("Skill source washed", saved, e)
			}
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			if e = docs.Publish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: saved.ID, ExpectedRevision: saved.Revision, ExpectedVersion: saved.Version}); e == nil {
				t.Fatal("Skill derived group source published")
			}
			queued, e := svc.Create(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			skill, e = knows.SetSkillStatus(f.ctx, knowledge.StatusCommand{ActorID: owner, OrganizationID: org, ID: skill.ID, ExpectedVersion: skill.Version, Status: "disabled"})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = svc.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID}); !errors.Is(e, execution.ErrForbidden) {
				t.Fatal("disabled Skill run exposed", e)
			}
			if _, e = svc.ProcessOne(context.Background(), "revoked-skill-worker"); e != nil {
				t.Fatal(e)
			}
			if calls.Load() != 2 {
				t.Fatal("disabled Skill called model")
			}
			var state string
			if e = f.db.Table("execution_runs").Where("id = ?", queued.Latest.ID).Select("status").Scan(&state).Error; e != nil || state != "blocked" {
				t.Fatal(state, e)
			}
			skill, e = knows.SetSkillStatus(f.ctx, knowledge.StatusCommand{ActorID: owner, OrganizationID: org, ID: skill.ID, ExpectedVersion: skill.Version, Status: "active"})
			if e != nil {
				t.Fatal(e)
			}
			held, e := svc.Create(f.ctx, command)
			if e != nil {
				t.Fatal(e)
			}
			hold.Store(true)
			finished := make(chan error, 1)
			go func() { _, e := svc.ProcessOne(context.Background(), "inflight-skill-worker"); finished <- e }()
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("model did not enter held request")
			}
			skill, e = knows.SetSkillStatus(f.ctx, knowledge.StatusCommand{ActorID: owner, OrganizationID: org, ID: skill.ID, ExpectedVersion: skill.Version, Status: "disabled"})
			if e != nil {
				t.Fatal(e)
			}
			release()
			select {
			case e = <-finished:
				if e != nil {
					t.Fatal(e)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("revoked Skill worker did not stop")
			}
			state = ""
			if e = f.db.Table("execution_runs").Where("id = ?", held.Latest.ID).Select("status").Scan(&state).Error; e != nil || state != "blocked" {
				t.Fatal("late Skill commit", state, e)
			}
			var ops int64
			if e = f.db.Table("execution_operations").Where("run_id = ?", held.Latest.ID).Count(&ops).Error; e != nil || ops != 0 {
				t.Fatal("revoked Skill wrote operations", ops, e)
			}
		})
	}
}
