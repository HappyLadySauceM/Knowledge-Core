package assembly_test

import (
	"context"
	"encoding/base64"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	runtime "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediainfra "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"testing"
	"time"
)

func TestMessageTaskPinsSourceAndNeverLaundersPrivateGroup(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			keys, _ := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := agentinfra.NewPolicy(nil)
			agents := agent.New(assembly.NewAgentWork(f.db, nil), keys, agentinfra.NewModels(policy), policy)
			c, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "source", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Writer", ConnectionID: c.ID, Model: "m", Enabled: true, Prompt: "Only delegated writes"})
			if e != nil {
				t.Fatal(e)
			}
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			d, e := docs.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Source", Slug: "source", Body: "fixed-source-before", Visibility: "organization"})
			if e != nil {
				t.Fatal(e)
			}
			outsider := f.account(t, "source-outsider@example.com").Snapshot()
			m, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), string(outsider.ID), orgdomain.RoleAdmin)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, m); e != nil {
				t.Fatal(e)
			}
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil))
			g, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Private origin", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			msg, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: g.ID, Body: "Use this exact discussion", References: []chat.Reference{{Kind: "document", ID: d.ID, Revision: 1}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = docs.Revise(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, ID: d.ID, Title: d.Title, Slug: d.Slug, Body: "changed-after-selection", Visibility: d.Visibility, ExpectedRevision: 1}); e != nil {
				t.Fatal(e)
			}
			blobs, e := mediainfra.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			ml := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			work := assembly.NewExecutionWork(f.db, nil, blobs, ml)
			var output string
			calls := 0
			engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
				calls++
				if !strings.Contains(in.Context, "fixed-source-before") || strings.Contains(in.Context, "changed-after-selection") {
					t.Fatal("message revision was not pinned", in.Context)
				}
				result, e := in.Executor.Invoke(ctx, "write_document", "source-write", `{"title":"Derived","slug":"derived","body":"Private discussion result"}`)
				output = result
				return "Saved private discussion", e
			})
			files, e := media.New(assembly.NewMediaWork(f.db, nil), blobs, ml)
			if e != nil {
				t.Fatal(e)
			}
			worker, e := execution.New(work, engine, files, execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			request := execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Explicit source task", Instruction: "Save only a new private draft", Source: execution.MessageSource{GroupID: g.ID, MessageID: msg.ID}, Delegation: execution.Delegation{Kind: "document", Action: "edit", Mode: "edit"}}
			task, e := worker.Create(f.ctx, request)
			if e != nil {
				t.Fatal(e)
			}
			if task.Source.MessageID != msg.ID || task.Latest.Snapshot.Message == nil {
				t.Fatal("source not persisted")
			}
			if _, e = worker.Get(f.ctx, execution.Query{ActorID: string(outsider.ID), OrganizationID: org, ID: task.ID}); e == nil {
				t.Fatal("private task leaked to group-external administrator")
			}
			rows, e := worker.List(f.ctx, execution.Query{ActorID: string(outsider.ID), OrganizationID: org})
			if e != nil || len(rows) != 0 {
				t.Fatal("private task title leaked", e, rows)
			}
			if ran, e := worker.ProcessOne(f.ctx, "source-worker"); !ran || e != nil {
				t.Fatal(ran, e)
			}
			run, e := worker.GetRun(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.Latest.ID})
			if e != nil || run.Status != "succeeded" {
				t.Fatal(run, e, output)
			}
			articles, e := docs.List(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, Search: "Derived"})
			if e != nil || len(articles) != 1 || len(articles[0].SourceGroups) != 1 || articles[0].SourceGroups[0] != g.ID {
				t.Fatal("result washed source", articles, e)
			}
			derived := articles[0]
			if _, e = docs.Get(f.ctx, content.ArticleQuery{ActorID: string(outsider.ID), OrganizationID: org, ID: derived.ID}); e == nil {
				t.Fatal("derived document leaked")
			}
			if e = docs.Publish(f.ctx, content.PublishCommand{ActorID: owner, OrganizationID: org, ID: derived.ID, ExpectedRevision: derived.Revision}); e == nil {
				t.Fatal("private group output became public")
			}
			queued, e := worker.Create(f.ctx, request)
			if e != nil {
				t.Fatal(e)
			}
			peer := f.account(t, "source-next-owner@example.com").Snapshot()
			membership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), string(peer.ID), orgdomain.RoleMember)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, membership); e != nil {
				t.Fatal(e)
			}
			g, e = chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: g.ID, Name: g.Name, ExpectedVersion: g.Version, Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: string(peer.ID), Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			g, e = chats.TransferOwnership(f.ctx, chat.Query{ActorID: owner, OrganizationID: org, GroupID: g.ID}, g.Version, string(peer.ID))
			if e != nil {
				t.Fatal(e)
			}
			if _, e = chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: string(peer.ID), OrganizationID: org, ID: g.ID, Name: g.Name, ExpectedVersion: g.Version, Participants: []chat.Participant{{ID: string(peer.ID), Kind: "human"}}}); e != nil {
				t.Fatal(e)
			}
			if _, e := worker.ProcessOne(f.ctx, "revoked-source-worker"); e != nil {
				t.Fatal(e)
			}
			if calls != 1 {
				t.Fatal("revoked source reached model", calls)
			}
			if e = work.Within(f.ctx, func(tx execution.Transaction) error {
				r, e := tx.Store.Run(f.ctx, org, queued.Latest.ID)
				if e == nil && r.Run.Snapshot().Status != "blocked" {
					t.Fatal("revoked run was not blocked", r.Run.Snapshot())
				}
				return e
			}); e != nil {
				t.Fatal(e)
			}
			if _, e = worker.GetRun(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.Latest.ID}); e == nil {
				t.Fatal("removed owner still read private run")
			}
			if _, e = worker.Retry(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID}); e == nil {
				t.Fatal("revoked human retried source task")
			}
			request.ActorID = string(outsider.ID)
			if _, e = worker.Create(f.ctx, request); !errors.Is(e, execution.ErrForbidden) {
				t.Fatal("source spoofing accepted", e)
			}
		})
	}
}
