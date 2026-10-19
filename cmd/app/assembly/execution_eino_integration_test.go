package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	infra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	bytes "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// TestExecutionRealEinoToolsAcrossRootTransactions drives claim, model calls, tool commits
// and finish through both SQL dialects so the SQLite and PostgreSQL execution paths are
// exercised end to end.
// TestExecutionRealEinoToolsAcrossRootTransactions 在两种 SQL 方言下贯通认领、模型调用、
// 工具提交与完成，端到端验证 SQLite 与 PostgreSQL 执行路径。
func TestExecutionRealEinoToolsAcrossRootTransactions(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			doc, e := docs.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: "Eino", Slug: "real-eino", Body: "before", Visibility: "private"})
			if e != nil {
				t.Fatal(e)
			}
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				var body struct {
					Messages []struct {
						Role string `json:"role"`
					}
				}
				if e := json.NewDecoder(r.Body).Decode(&body); e != nil {
					t.Error(e)
				}
				tools := 0
				for _, m := range body.Messages {
					if m.Role == "tool" {
						tools++
					}
				}
				w.Header().Set("Content-Type", "application/json")
				switch tools {
				case 0:
					fmt.Fprintf(w, `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"read","type":"function","function":{"name":"read_document","arguments":%q}}]}}]}`, fmt.Sprintf(`{"id":%q}`, doc.ID))
				case 1:
					fmt.Fprintf(w, `{"choices":[{"index":0,"finish_reason":"tool_calls","message":{"role":"assistant","tool_calls":[{"id":"write","type":"function","function":{"name":"write_document","arguments":%q}}]}}]}`, fmt.Sprintf(`{"id":%q,"body":"real Eino saved"}`, doc.ID))
				default:
					fmt.Fprint(w, `{"choices":[{"index":0,"finish_reason":"stop","message":{"role":"assistant","content":"saved"}}]}`)
				}
			}))
			defer server.Close()
			keys, _ := infra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := infra.NewPolicy([]string{server.URL})
			models := infra.NewModels(policy)
			agentWork := assembly.NewAgentWork(f.db, nil)
			agents := agent.New(agentWork, keys, models, policy)
			conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "real", Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Writer", Prompt: "No elevation", ConnectionID: conn.ID, Model: "m", Enabled: true})
			if e != nil {
				t.Fatal(e)
			}
			blobs, e := bytes.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			ml := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			stager, _ := media.New(assembly.NewMediaWork(f.db, nil), blobs, ml)
			service, e := execution.New(assembly.NewExecutionWork(f.db, nil, blobs, ml), infra.NewRuntime(agentWork, keys, models), stager, execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			task, e := service.Create(f.ctx, execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Real Eino", Instruction: "Update selected document", Delegation: execution.Delegation{Kind: "document", Action: "edit", Mode: "edit", Targets: []string{doc.ID}}})
			if e != nil {
				t.Fatal(e)
			}
			if ran, e := service.ProcessOne(context.Background(), "real-worker"); !ran || e != nil {
				t.Fatal("worker", ran, e)
			}
			state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
			if e != nil || state.Latest.Status != "succeeded" || len(state.Latest.Operations) != 2 {
				t.Fatalf("state %s, reason %s, calls %d, error %v", state.Latest.Status, state.Latest.Failure, calls.Load(), e)
			}
			saved, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: doc.ID})
			if e != nil || saved.EditorID != owner || saved.EditorAgentID != a.ID || saved.Revision != 2 {
				t.Fatal("Agent and human attribution", saved, e)
			}
		})
	}
}
