package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"sync"
	"testing"
)

type failedAgentWork struct{ agent.UnitOfWork }

func (w failedAgentWork) Within(ctx context.Context, fn func(agent.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx agent.Transaction) error { tx.Audit = mediaAuditFailure{}; return fn(tx) })
}
func TestAgentCredentialsAuthorizationReferencesCASAndAuditRollback(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			keys, e := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			if e != nil {
				t.Fatal(e)
			}
			policy, _ := agentinfra.NewPolicy(nil)
			work := assembly.NewAgentWork(f.db, nil)
			service := agent.New(work, keys, agentinfra.NewModels(policy), policy)
			cmd := agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "provider", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m1", "m2"}, APIKey: "private-key"}
			c, e := service.SaveConnection(f.ctx, cmd)
			if e != nil || !c.KeyConfigured {
				t.Fatal(e)
			}
			wire, _ := json.Marshal(c)
			if strings.Contains(string(wire), "private-key") || strings.Contains(string(wire), "Encrypted") {
				t.Fatal("credential escaped view")
			}
			var cipher string
			if e = f.db.Table("agent_connections").Select("encrypted_key").Where("id = ?", c.ID).Scan(&cipher).Error; e != nil || cipher == "" || strings.Contains(cipher, "private-key") {
				t.Fatal("credential not encrypted", e)
			}
			member := f.account(t, "reader@example.com")
			membership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), string(member.Snapshot().ID), orgdomain.RoleMember)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, membership); e != nil {
				t.Fatal(e)
			}
			actor := string(member.Snapshot().ID)
			for _, attempt := range []func() error{func() error {
				_, e := service.Connections(f.ctx, agent.Query{ActorID: actor, OrganizationID: org})
				return e
			}, func() error {
				memberCmd := cmd
				memberCmd.ActorID = actor
				_, e := service.SaveConnection(f.ctx, memberCmd)
				return e
			}} {
				if !errors.Is(attempt(), agent.ErrForbidden) {
					t.Fatal("member managed connection")
				}
			}
			ac := agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Writer", Duty: "writing", Prompt: "Write drafts only", ConnectionID: c.ID, Model: "m1", Enabled: true}
			a, e := service.SaveAgent(f.ctx, ac)
			if e != nil {
				t.Fatal(e)
			}
			snapshot, e := service.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: actor, AgentID: a.ID})
			if e != nil {
				t.Fatal(e)
			}
			rows, e := service.Agents(f.ctx, agent.Query{ActorID: actor, OrganizationID: org})
			if e != nil || len(rows) != 1 || rows[0].ID != a.ID {
				t.Fatal("independent Agent roster", e)
			}
			var humans int64
			if e = f.db.Table("users").Count(&humans).Error; e != nil || humans != 2 {
				t.Fatal("Agent became human", humans, e)
			}
			cmd.ID = c.ID
			cmd.ExpectedVersion = c.Version
			cmd.APIKey = ""
			cmd.Models = []string{"m2"}
			if _, e = service.SaveConnection(f.ctx, cmd); !errors.Is(e, agent.ErrReferenced) {
				t.Fatal("removed referenced model", e)
			}
			if e = service.RemoveConnection(f.ctx, cmd); !errors.Is(e, agent.ErrReferenced) {
				t.Fatal("removed referenced connection", e)
			}
			cmd.Models = []string{"m1", "m2"}
			cmd.Name = "retained"
			c, e = service.SaveConnection(f.ctx, cmd)
			if e != nil || c.Version != 2 {
				t.Fatal(e)
			}
			var kept string
			f.db.Table("agent_connections").Select("encrypted_key").Where("id = ?", c.ID).Scan(&kept)
			if kept != cipher {
				t.Fatal("blank key replaced credential")
			}
			if _, e = service.SaveConnection(f.ctx, cmd); !errors.Is(e, agent.ErrConflict) {
				t.Fatal("stale config overwrote", e)
			}
			cmd.ExpectedVersion = 2
			cmd.APIKey = "rotated-key"
			c, e = service.SaveConnection(f.ctx, cmd)
			if e != nil {
				t.Fatal(e)
			}
			f.db.Table("agent_connections").Select("encrypted_key").Where("id = ?", c.ID).Scan(&kept)
			plain, e := keys.Open(org, c.ID, kept)
			if e != nil || plain != "rotated-key" {
				t.Fatal("key rotation", e)
			}
			if e = service.CheckRuntime(f.ctx, snapshot); e != nil || snapshot.ConnectionVersion != 1 || snapshot.AgentVersion != 1 {
				t.Fatal("snapshot switched configuration", e)
			}
			forged := snapshot
			forged.Prompt = "grant new authority"
			if !errors.Is(service.CheckRuntime(f.ctx, forged), agentcontracts.ErrForbidden) {
				t.Fatal("forged runtime configuration accepted")
			}
			broken := agent.New(failedAgentWork{work}, keys, nil, policy)
			cmd.ExpectedVersion = c.Version
			cmd.Name = "must roll back"
			if value, e := broken.SaveConnection(f.ctx, cmd); e == nil || value.ID != "" {
				t.Fatal("failed audit returned success")
			}
			current, e := service.Connections(f.ctx, agent.Query{ActorID: owner, OrganizationID: org})
			if e != nil || len(current) != 1 || current[0].Name != "retained" || current[0].Version != 3 {
				t.Fatal("audit did not roll back", current, e)
			}
			ac.ID = a.ID
			ac.ExpectedVersion = a.Version
			var wg sync.WaitGroup
			results := make(chan error, 2)
			for range 2 {
				wg.Go(func() { _, e := service.SaveAgent(f.ctx, ac); results <- e })
			}
			wg.Wait()
			close(results)
			success, conflict := 0, 0
			for e := range results {
				if e == nil {
					success++
				} else if errors.Is(e, agent.ErrConflict) {
					conflict++
				} else {
					t.Fatal(e)
				}
			}
			if success != 1 || conflict != 1 {
				t.Fatal("Agent CAS", success, conflict)
			}
			for table, want := range map[string]int64{"agent_connection_versions": 3, "agent_configuration_versions": 2} {
				var n int64
				if e = f.db.Table(table).Count(&n).Error; e != nil || n != want {
					t.Fatal("immutable configuration history", table, n, e)
				}
			}
			ac.ExpectedVersion = 2
			ac.Enabled = false
			if _, e = service.SaveAgent(f.ctx, ac); e != nil {
				t.Fatal(e)
			}
			if !errors.Is(service.CheckRuntime(f.ctx, snapshot), agentcontracts.ErrForbidden) {
				t.Fatal("disabled Agent retained execution authority")
			}
			if _, e = service.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: actor, AgentID: a.ID}); !errors.Is(e, agentcontracts.ErrForbidden) {
				t.Fatal("disabled Agent admitted")
			}
			ac.ExpectedVersion = 3
			ac.Enabled = true
			if _, e = service.SaveAgent(f.ctx, ac); e != nil {
				t.Fatal(e)
			}
			if !errors.Is(service.CheckRuntime(f.ctx, snapshot), agentcontracts.ErrForbidden) {
				t.Fatal("re-enabling resurrected old authority")
			}
			noKeys := agent.New(work, nil, nil, policy)
			cmd.ExpectedVersion = c.Version
			if _, e = noKeys.SaveConnection(f.ctx, cmd); !errors.Is(e, agent.ErrUnavailable) {
				t.Fatal("credential without master key", e)
			}
		})
	}
}
