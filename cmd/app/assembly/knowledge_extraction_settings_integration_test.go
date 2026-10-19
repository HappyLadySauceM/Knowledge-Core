package assembly_test

import (
	"encoding/base64"
	"errors"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	collab "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/contracts"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"testing"
)

func TestExtractionSettingsAndHumanWindowsPreserveAuthorityCASAndAudit(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			reader := string(f.account(t, "extraction-reader@example.com").Snapshot().ID)
			membership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), reader, orgdomain.RoleMember)
			if e != nil {
				t.Fatal(e)
			}
			if e = f.orgs.InsertMembership(f.ctx, membership); e != nil {
				t.Fatal(e)
			}
			keys, _ := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := agentinfra.NewPolicy(nil)
			agents := agent.New(assembly.NewAgentWork(f.db, nil), keys, agentinfra.NewModels(policy), policy)
			connection, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "Extraction connection", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "test-key"})
			if e != nil {
				t.Fatal(e)
			}
			robot, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Extraction Agent", Duty: "Extract bounded evidence", Prompt: "Do not infer authority", ConnectionID: connection.ID, Model: "m", Enabled: true})
			if e != nil {
				t.Fatal(e)
			}
			service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil))
			config, e := service.ExtractionConfiguration(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org})
			if e != nil || config.Version != 1 || config.AgentID != "" {
				t.Fatal(config, e)
			}
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil, 0))
			group, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Human window", Participants: []chat.Participant{{ID: owner, Kind: "human"}, {ID: reader, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.ConfigureQuietWindow(f.ctx, knowledge.QuietWindowCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Enabled: true, ExpectedVersion: 1}); !errors.Is(e, knowledge.ErrUnavailable) {
				t.Fatal("enabled without site Agent", e)
			}
			command := knowledge.ExtractionConfigurationCommand{ActorID: owner, OrganizationID: org, AgentID: robot.ID, ExpectedVersion: 1}
			failed := knowledge.New(knowledgeFailWork{base: assembly.NewKnowledgeWork(f.db, nil)})
			if _, e = failed.ConfigureExtraction(f.ctx, command); e == nil {
				t.Fatal("configuration audit failure committed")
			}
			config, e = service.ExtractionConfiguration(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org})
			if e != nil || config.Version != 1 {
				t.Fatal("configuration rollback", config, e)
			}
			config, e = service.ConfigureExtraction(f.ctx, command)
			if e != nil || config.Version != 2 || config.AgentID != robot.ID {
				t.Fatal(config, e)
			}
			if _, e = service.ConfigureExtraction(f.ctx, command); !errors.Is(e, knowledge.ErrConflict) {
				t.Fatal("stale configuration accepted", e)
			}
			command.ActorID = reader
			command.ExpectedVersion = 2
			if _, e = service.ConfigureExtraction(f.ctx, command); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("member configured site Agent", e)
			}
			quietCommand := knowledge.QuietWindowCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Enabled: true, ExpectedVersion: 1}
			if _, e = failed.ConfigureQuietWindow(f.ctx, quietCommand); e == nil {
				t.Fatal("quiet authorization half committed")
			}
			quiet, e := service.QuietWindow(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: group.ID})
			if e != nil || quiet.Enabled || quiet.Version != 1 {
				t.Fatal(quiet, e)
			}
			quiet, e = service.ConfigureQuietWindow(f.ctx, quietCommand)
			if e != nil || !quiet.Enabled || quiet.AuthorizerID != owner || quiet.Version != 2 {
				t.Fatal(quiet, e)
			}
			quietCommand.ActorID = reader
			quietCommand.ExpectedVersion = 2
			if _, e = service.ConfigureQuietWindow(f.ctx, quietCommand); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("non-owner changed background principal", e)
			}
			first, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: "First human statement"})
			if e != nil {
				t.Fatal(e)
			}
			second, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: reader, OrganizationID: org, GroupID: group.ID, Body: "Second human statement"})
			if e != nil {
				t.Fatal(e)
			}
			window, e := chats.CaptureWindow(f.ctx, collab.WindowRequest{OrganizationID: org, ActorID: owner, GroupID: group.ID, Limit: 1})
			if e != nil || len(window.Messages) != 1 || window.Messages[0].ID != first.ID || window.Through != first.Sequence || window.HeadSequence != second.Sequence || !window.HeadAt.Equal(second.CreatedAt) || !window.HasMore {
				t.Fatal("bounded oldest-first range", window, e)
			}
			next, e := chats.CaptureWindow(f.ctx, collab.WindowRequest{OrganizationID: org, ActorID: owner, GroupID: group.ID, After: window.Through})
			if e != nil || len(next.Messages) != 1 || next.Messages[0].ID != second.ID || next.HasMore {
				t.Fatal("cursor skipped human evidence", next, e)
			}
			if e = chats.CheckWindow(f.ctx, window, reader); e != nil {
				t.Fatal("current peer denied fixed range", e)
			}
			forged := window
			forged.Messages = append([]collab.WindowMessage(nil), window.Messages...)
			forged.Messages[0].Body = "forged"
			if e = chats.CheckWindow(f.ctx, forged, owner); e == nil {
				t.Fatal("forged human evidence accepted")
			}
			group, e = chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, ID: group.ID, Name: group.Name, Participants: []chat.Participant{{ID: owner, Kind: "human"}}, ExpectedVersion: group.Version})
			if e != nil {
				t.Fatal(e)
			}
			if e = chats.CheckWindow(f.ctx, window, reader); e == nil {
				t.Fatal("revoked reader kept fixed window")
			}
			if _, e = service.QuietWindow(f.ctx, knowledge.Query{ActorID: reader, OrganizationID: org, ID: group.ID}); !errors.Is(e, knowledge.ErrForbidden) {
				t.Fatal("quiet configuration disclosed after removal", e)
			}
		})
	}
}
