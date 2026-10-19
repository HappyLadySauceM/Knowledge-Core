package assembly_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentcontracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
)

type emptyKeyCheckpoints struct{}

func (emptyKeyCheckpoints) Get(context.Context, string) ([]byte, bool, error) { return nil, false, nil }
func (emptyKeyCheckpoints) Set(context.Context, string, []byte) error         { return nil }

// TestRuntimeExecutesConnectionsWithoutStoredSecret proves keyless connections (for example
// an intranet OpenAI-compatible endpoint) can execute instead of failing in the key store.
// TestRuntimeExecutesConnectionsWithoutStoredSecret 证明无密钥连接（例如内网兼容端点）
// 可以直接执行，而不是在密钥存储处失败。
func TestRuntimeExecutesConnectionsWithoutStoredSecret(t *testing.T) {
	f := organizationFixture(t, "sqlite")
	org, owner := organizationOwner(t, f)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer server.Close()
	keys, e := infra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	policy, e := infra.NewPolicy([]string{server.URL})
	if e != nil {
		t.Fatal(e)
	}
	models := infra.NewModels(policy)
	agentWork := assembly.NewAgentWork(f.db, nil)
	agents := agent.New(agentWork, keys, models, policy)
	conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "keyless", Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}})
	if e != nil {
		t.Fatal(e)
	}
	if conn.KeyConfigured {
		t.Fatal("keyless connection reported a stored credential")
	}
	a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Keyless writer", Prompt: "Answer briefly", ConnectionID: conn.ID, Model: "m", Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := agents.CaptureRuntime(f.ctx, agentcontracts.RuntimeRequest{OrganizationID: org, InitiatorID: owner, AgentID: a.ID})
	if e != nil {
		t.Fatal(e)
	}
	runtime := infra.NewRuntime(agentWork, keys, models)
	output, e := runtime.Execute(f.ctx, agentcontracts.RuntimeInput{Snapshot: snapshot, RunID: schemaID(t), Instruction: "Say ok", CheckPoints: emptyKeyCheckpoints{}})
	if e != nil {
		t.Fatal("keyless execution failed", e)
	}
	if output != "ok" {
		t.Fatal("unexpected model output", output)
	}
}
