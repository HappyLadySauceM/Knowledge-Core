package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	bytes "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
)

// extractionFixtures wires a real extraction pipeline whose model output is scripted per run.
// extractionFixtures 搭建真实提炼管线，其模型输出按轮次脚本化。
func extractionFixtures(t *testing.T, f *fixture, org, owner, groupID string, inner func() string) *execution.Service {
	t.Helper()
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		payload, e := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": inner()}}}})
		if e != nil {
			t.Errorf("marshal model response: %v", e)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(payload)
	}))
	t.Cleanup(server.Close)
	keys, e := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	policy, e := agentinfra.NewPolicy([]string{server.URL})
	if e != nil {
		t.Fatal(e)
	}
	models := agentinfra.NewModels(policy)
	agentWork := assembly.NewAgentWork(f.db, nil)
	agents := agent.New(agentWork, keys, models, policy)
	conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: fmt.Sprintf("extraction-%d", calls), Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}, APIKey: "key"})
	if e != nil {
		t.Fatal(e)
	}
	robot, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Extractor", Duty: "Extraction", Prompt: "Only summarize the fixed human window", ConnectionID: conn.ID, Model: "m", Enabled: true})
	if e != nil {
		t.Fatal(e)
	}
	service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil, 20))
	if _, e = service.ConfigureExtraction(f.ctx, knowledge.ExtractionConfigurationCommand{OrganizationID: org, ActorID: owner, AgentID: robot.ID, ExpectedVersion: 1}); e != nil {
		t.Fatal(e)
	}
	blobs, e := bytes.NewLocalBytes(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = blobs.Close() })
	limits := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
	stager, _ := media.New(assembly.NewMediaWork(f.db, nil), blobs, limits)
	worker, e := execution.New(assembly.NewExecutionWork(f.db, nil, blobs, limits), agentinfra.NewRuntime(agentWork, keys, models), stager, execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute})
	if e != nil {
		t.Fatal(e)
	}
	return worker
}

func candidatePayload(change, instruction, messageID string) string {
	return fmt.Sprintf(`{"candidates":[{"domain":"Release","change":%q,"reason":"消息定义了发布规则","skill_instruction":%q,"content":{"conclusion":"必须先审阅再发布","evidence":"独立证据","scope":"所有发布","example":"先审核再发布","questions":[],"fragments":[]},"message_ids":[%q]}]}`, change, instruction, messageID)
}

// TestFailedExtractionKeepsCursorAndAuditsDrops proves a failed window stays un-consumed so
// the same messages are retried, and rejected model candidates leave an audit trail instead
// of disappearing silently.
// TestFailedExtractionKeepsCursorAndAuditsDrops 证明失败窗口不消耗游标、同批消息可重试，
// 且被拒绝的模型候选留下审计痕迹而不是静默消失。
func TestFailedExtractionKeepsCursorAndAuditsDrops(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil, 20))
			group, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Retry group", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			first, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: "发布规则必须先审阅再发布"})
			if e != nil {
				t.Fatal(e)
			}
			var payload atomic.Value
			worker := extractionFixtures(t, f, org, owner, group.ID, func() string {
				return payload.Load().(string)
			})
			service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil, 20))
			if _, e = service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "发布规则", Description: "固定目录别名匹配", Aliases: []string{"Release"}, Maintainers: []string{owner}}); e != nil {
				t.Fatal(e)
			}
			// First run: the model invents an unknown change kind; every candidate is rejected.
			// 第一次运行：模型给出未知变更类型，所有候选被拒绝。
			payload.Store(candidatePayload("bogus", "", first.ID))
			queued, e := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"})
			if e != nil {
				t.Fatal(e)
			}
			if ran, e := worker.ProcessOne(context.Background(), "retry-worker"); !ran || e != nil {
				t.Fatal(ran, e)
			}
			record, e := service.Extraction(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: queued.ID})
			if e != nil || record.Status != "failed" {
				t.Fatal("rejected candidates did not fail the run", record, e)
			}
			// The window is un-consumed: the same message range can be extracted again.
			// 窗口未被消耗：同一消息范围可再次提炼。
			payload.Store(candidatePayload("new", "", first.ID))
			again, e := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"})
			if e != nil {
				t.Fatal("failed window was consumed", e)
			}
			if ran, e := worker.ProcessOne(f.ctx, "retry-worker-2"); !ran || e != nil {
				t.Fatal(ran, e)
			}
			recovered, e := service.Extraction(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: again.ID})
			if e != nil || recovered.Status != "succeeded" || recovered.Through != first.Sequence {
				t.Fatal("retry did not cover the original window", recovered, e)
			}
			var dropped int64
			if e = f.db.Table("audit_events").Where("action = ?", "knowledge.candidate.dropped").Count(&dropped).Error; e != nil || dropped == 0 {
				t.Fatal("rejected candidates left no audit trail", dropped, e)
			}
			candidates, e := service.Candidates(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org})
			if e != nil || len(candidates) != 1 || candidates[0].Status != "pending" {
				t.Fatal("retry did not register exactly one pending candidate", candidates, e)
			}
		})
	}
}

// TestOversizedSkillInstructionIsRejectedNotSilent proves a model-authored skill instruction
// beyond the domain limit fails the extraction visibly and keeps the window for a corrected retry.
// TestOversizedSkillInstructionIsRejectedNotSilent 证明超出领域上限的模型 Skill 指令让提炼
// 显式失败并保留窗口以便纠正后重试，而不是静默消失。
func TestOversizedSkillInstructionIsRejectedNotSilent(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil, 20))
			group, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Oversized group", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			first, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: "发布规则必须先审阅再发布"})
			if e != nil {
				t.Fatal(e)
			}
			var payload atomic.Value
			worker := extractionFixtures(t, f, org, owner, group.ID, func() string {
				return payload.Load().(string)
			})
			service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil, 20))
			if _, e = service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "发布规则", Description: "固定目录别名匹配", Aliases: []string{"Release"}, Maintainers: []string{owner}}); e != nil {
				t.Fatal(e)
			}
			payload.Store(candidatePayload("new", strings.Repeat("长", 16001), first.ID))
			queued, e := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"})
			if e != nil {
				t.Fatal(e)
			}
			if ran, e := worker.ProcessOne(context.Background(), "oversized-worker"); !ran || e != nil {
				t.Fatal(ran, e)
			}
			record, e := service.Extraction(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: queued.ID})
			if e != nil || record.Status != "failed" || record.Failure != "model exceeded candidate bounds" {
				t.Fatal("oversized instruction did not fail visibly", record, e)
			}
			// The window stays un-consumed for a corrected retry; the parser-level bound
			// rejects the run before any candidate is audited or saved.
			// 窗口保留以便纠正后重试；解析层上限在任何候选被审计或保存前拒绝该轮。
			if _, e = service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"}); e != nil {
				t.Fatal("failed window was consumed", e)
			}
		})
	}
}
