package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
)

type runtimeToolResult struct{ calls atomic.Int32 }

func (t *runtimeToolResult) Invoke(_ context.Context, name, id, arguments string) (string, error) {
	if id != "call_1" || name != "save_document" || arguments != `{"body":"draft"}` {
		return "", agent.ErrInvalid
	}
	t.calls.Add(1)
	return `{"saved":true}`, nil
}

type runtimeCheckpoint struct {
	mu   sync.Mutex
	data map[string][]byte
}

func (s *runtimeCheckpoint) Get(_ context.Context, id string) ([]byte, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.data[id]
	return append([]byte(nil), b...), ok, nil
}
func (s *runtimeCheckpoint) Set(_ context.Context, id string, b []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.data = map[string][]byte{}
	}
	s.data[id] = append([]byte(nil), b...)
	return nil
}
func TestRuntimeRunsActualEinoToolLoopWithPinnedConfiguration(t *testing.T) {
	f := organizationFixture(t, "sqlite")
	org, owner := organizationOwner(t, f)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer original-key" {
			t.Error("runtime switched credential")
		}
		var body map[string]json.RawMessage
		if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
			t.Error(e)
			w.WriteHeader(400)
			return
		}
		if string(body["model"]) != `"m1"` {
			t.Error("runtime switched model")
		}
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) == 1 {
			_, _ = w.Write([]byte(`{"id":"first","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"save_document","arguments":"{\"body\":\"draft\"}"}}]},"finish_reason":"tool_calls"}]}`))
			return
		}
		if !strings.Contains(string(body["messages"]), `\"saved\":true`) {
			t.Error("tool result not returned to model", string(body["messages"]))
		}
		_, _ = w.Write([]byte(`{"id":"second","object":"chat.completion","model":"m1","choices":[{"index":0,"message":{"role":"assistant","content":"Saved through the authorized tool."},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	policy, e := infra.NewPolicy([]string{server.URL + "/v1"})
	if e != nil {
		t.Fatal(e)
	}
	keys, e := infra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	models := infra.NewModels(policy)
	work := assembly.NewAgentWork(f.db, nil)
	service := agent.New(work, keys, models, policy)
	command := agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "original", Protocol: "openai", BaseURL: server.URL + "/v1", Models: []string{"m1", "m2"}, APIKey: "original-key"}
	c, e := service.SaveConnection(f.ctx, command)
	if e != nil {
		t.Fatal(e)
	}
	a, e := service.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "writer", ConnectionID: c.ID, Model: "m1", Prompt: `Configuration with literal {"scope":"draft"} braces.`, Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	snapshot, e := service.CaptureRuntime(f.ctx, contracts.RuntimeRequest{OrganizationID: org, InitiatorID: owner, AgentID: a.ID})
	if e != nil {
		t.Fatal(e)
	}
	command.ID = c.ID
	command.ExpectedVersion = c.Version
	command.APIKey = "new-key"
	if _, e = service.SaveConnection(f.ctx, command); e != nil {
		t.Fatal(e)
	}
	executor := &runtimeToolResult{}
	engine := infra.NewRuntime(work, keys, models)
	result, e := engine.Execute(f.ctx, contracts.RuntimeInput{Snapshot: snapshot, RunID: schemaID(t), Instruction: "Save the delegated draft with the supplied tool.", Context: "Authorized document snapshot", Tools: []contracts.ToolDefinition{{Name: "save_document", Description: "Save only the delegated draft", Parameters: `{"type":"object","properties":{"body":{"type":"string"}},"required":["body"],"additionalProperties":false}`}}, Executor: executor, CheckPoints: &runtimeCheckpoint{}})
	if e != nil || result != "Saved through the authorized tool." || requests.Load() != 2 || executor.calls.Load() != 1 {
		t.Fatal("Eino tool loop", result, e, requests.Load(), executor.calls.Load())
	}
}
