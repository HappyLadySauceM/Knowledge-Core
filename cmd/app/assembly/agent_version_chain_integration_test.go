package assembly_test

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
)

// TestConnectionVersionChainRejectsStaleWrites proves connection versions are immutable
// history: stale CAS writes conflict and disabled agents stop capturing runtime snapshots.
// TestConnectionVersionChainRejectsStaleWrites 证明连接版本是不可变历史：过期 CAS 写入冲突，
// 停用的 Agent 不再捕获运行快照。
func TestConnectionVersionChainRejectsStaleWrites(t *testing.T) {
	f := organizationFixture(t, "sqlite")
	org, owner := organizationOwner(t, f)
	keys, e := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	policy, e := agentinfra.NewPolicy(nil)
	if e != nil {
		t.Fatal(e)
	}
	agents := agent.New(assembly.NewAgentWork(f.db, nil), keys, agentinfra.NewModels(policy), policy)
	conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "chain", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "key"})
	if e != nil || conn.Version != 1 {
		t.Fatal(conn, e)
	}
	bumped, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, ID: conn.ID, Name: "chain-2", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "key", ExpectedVersion: 1})
	if e != nil || bumped.Version != 2 || bumped.KeyConfigured != conn.KeyConfigured {
		t.Fatal("expected version write did not advance the chain", bumped, e)
	}
	if _, e = agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, ID: conn.ID, Name: "stale", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "key", ExpectedVersion: 1}); !errors.Is(e, agent.ErrConflict) {
		t.Fatal("stale version write accepted", e)
	}
	a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Snapshot writer", Prompt: "Stay bounded", ConnectionID: conn.ID, Model: "m", Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := agents.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: owner, AgentID: a.ID})
	if e != nil || snapshot.ConnectionVersion != 2 {
		t.Fatal("runtime captured a stale connection", snapshot, e)
	}
	if _, e = agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, ID: a.ID, Name: "Snapshot writer", Prompt: "Stay bounded", ConnectionID: conn.ID, Model: "m", Enabled: false, ExpectedVersion: 1}); e != nil {
		t.Fatal(e)
	}
	if _, e = agents.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: owner, AgentID: a.ID}); !errors.Is(e, agentcontracts.ErrForbidden) {
		t.Fatal("disabled agent still captured runtime", e)
	}
	if _, e = agents.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: owner, AgentID: a.ID}); e == nil {
		t.Fatal("second capture of disabled agent succeeded")
	}
}
