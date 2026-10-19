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

func TestRealExtractionPipelineRegistersPendingCandidates(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			chats := chat.New(assembly.NewCollaborationWork(f.db, nil, 20))
			group, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Extraction group", Participants: []chat.Participant{{ID: owner, Kind: "human"}}})
			if e != nil {
				t.Fatal(e)
			}
			first, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: "发布规则必须先审阅再发布"})
			if e != nil {
				t.Fatal(e)
			}
			var calls int
			var sourceMessage atomic.Value
			sourceMessage.Store(first.ID)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				change := "new"
				if calls > 1 {
					change = "duplicate"
				}
				inner := fmt.Sprintf(`{"candidates":[{"domain":"Release","change":%q,"reason":"消息定义了发布规则","content":{"conclusion":"必须先审阅再发布","evidence":%q,"scope":"所有发布","example":"先审核再发布","questions":[],"fragments":[]},"message_ids":[%q]}]}`, change, fmt.Sprintf("第%d条独立证据", calls), sourceMessage.Load().(string))
				payload, e := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": inner}}}})
				if e != nil {
					t.Errorf("marshal model response: %v", e)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(payload)
			}))
			defer server.Close()
			keys, _ := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := agentinfra.NewPolicy([]string{server.URL})
			models := agentinfra.NewModels(policy)
			agentWork := assembly.NewAgentWork(f.db, nil)
			agents := agent.New(agentWork, keys, models, policy)
			conn, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "extraction", Protocol: "openai", BaseURL: server.URL, Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			robot, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Extractor", Duty: "Extraction", Prompt: "Only summarize the fixed human window", ConnectionID: conn.ID, Model: "m", Enabled: true})
			if e != nil {
				t.Fatal(e)
			}
			service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil, 20))
			d, e := service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "发布规则", Description: "固定目录别名匹配", Aliases: []string{"Release"}, Maintainers: []string{owner}})
			if e != nil {
				t.Fatal(e)
			}
			if _, e = service.ConfigureExtraction(f.ctx, knowledge.ExtractionConfigurationCommand{OrganizationID: org, ActorID: owner, AgentID: robot.ID, ExpectedVersion: 1}); e != nil {
				t.Fatal(e)
			}
			record, e := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"})
			if e != nil {
				t.Fatal(e)
			}
			blobs, e := bytes.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			limits := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			stager, _ := media.New(assembly.NewMediaWork(f.db, nil), blobs, limits)
			worker, e := execution.New(assembly.NewExecutionWork(f.db, nil, blobs, limits), agentinfra.NewRuntime(agentWork, keys, models), stager, execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute})
			if e != nil {
				t.Fatal(e)
			}
			if ran, e := worker.ProcessOne(context.Background(), "extraction-worker"); !ran || e != nil {
				t.Fatal("extraction run was not processed", ran, e)
			}
			if calls != 1 {
				t.Fatal("unexpected model call count", calls)
			}
			records, e := service.Extractions(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: group.ID})
			if e != nil || len(records) != 1 || records[0].Status != "succeeded" {
				t.Fatal("extraction did not finish", records, e)
			}
			if records[0].After != 0 || records[0].Through != first.Sequence {
				t.Fatal("extraction range is not the human window", records[0])
			}
			candidates, e := service.Candidates(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org})
			if e != nil || len(candidates) != 1 {
				t.Fatal("model candidates were not registered", candidates, e)
			}
			if candidates[0].Status != "pending" || candidates[0].Change != "new" || candidates[0].InitiatorID != owner {
				t.Fatal("candidate not pending or misattributed", candidates[0])
			}
			if len(candidates[0].Sources) == 0 || candidates[0].Sources[0].GroupID != group.ID || len(candidates[0].Sources[0].MessageIDs) == 0 || candidates[0].Sources[0].MessageIDs[0] != first.ID {
				t.Fatal("candidate does not cite the fixed human message", candidates[0])
			}
			if record.RunID == "" || candidates[0].DomainID != d.ID || candidates[0].Base.Domain != d.Version {
				t.Fatal("extraction lost its run or exact pinned domain", record, candidates[0])
			}
			if _, e = service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"}); e == nil {
				t.Fatal("extracted range was silently re-admitted")
			}
			// Repeated conclusions from different real messages must only append sources, even across approval ordering.
			// 不同真实消息重复提炼同一结论时仅追加来源，审核先后变化也不能重复建立正文或 Skill。
			extractAgain := func(body string) knowledge.CandidateView {
				t.Helper()
				message, err := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: body})
				if err != nil {
					t.Fatal(err)
				}
				sourceMessage.Store(message.ID)
				queued, err := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "manual"})
				if err != nil {
					t.Fatal(err)
				}
				if ran, err := worker.ProcessOne(f.ctx, "repeat-extraction-worker"); !ran || err != nil {
					t.Fatal(ran, err)
				}
				completed, err := service.Extraction(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: queued.ID})
				if err != nil || len(completed.CandidateIDs) != 1 {
					t.Fatal("repeat extraction lost candidate", completed, err)
				}
				result, err := service.Candidate(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: completed.CandidateIDs[0]})
				if err != nil {
					t.Fatal(err)
				}
				return result
			}
			beforeApproval := extractAgain("另一条消息再次确认：必须先审阅再发布")
			if beforeApproval.Base.KnowledgeID != "" {
				t.Fatal("invented target before knowledge exists", beforeApproval)
			}
			if _, err := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: beforeApproval.ID, ExpectedVersion: beforeApproval.Version, WithSkill: true}); err == nil {
				t.Fatal("unresolved duplicate created a new document")
			}
			approved, err := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: candidates[0].ID, ExpectedVersion: candidates[0].Version, WithSkill: true})
			if err != nil {
				t.Fatal(err)
			}
			original, err := service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: approved.Applied.KnowledgeID})
			if err != nil {
				t.Fatal(err)
			}
			originalSkill, err := service.Skill(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: approved.Applied.SkillID})
			if err != nil {
				t.Fatal(err)
			}
			merge := func(candidate knowledge.CandidateView) {
				t.Helper()
				result, err := service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: candidate.ID, ExpectedVersion: candidate.Version, WithSkill: true})
				if err != nil || result.Status != "accepted" || result.Applied.KnowledgeID != original.ID || result.Applied.Knowledge != original.Revision {
					t.Fatal("duplicate did not merge", result, err)
				}
			}
			failed := knowledge.New(knowledgeFailWork{base: assembly.NewKnowledgeWork(f.db, nil, 20)})
			if _, err = failed.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: beforeApproval.ID, ExpectedVersion: beforeApproval.Version, WithSkill: true}); err == nil {
				t.Fatal("duplicate audit failure committed")
			}
			pending, err := service.Candidate(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: beforeApproval.ID})
			if err != nil || pending.Status != "pending" || pending.Version != beforeApproval.Version || pending.Base.KnowledgeID != "" {
				t.Fatal("failed duplicate binding was partly saved", pending, err)
			}
			unchanged, err := service.Entry(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: original.ID})
			if err != nil || len(unchanged.Sources) != 1 || unchanged.DocumentRevision != original.DocumentRevision {
				t.Fatal("failed duplicate source merge survived", unchanged, err)
			}
			merge(beforeApproval)
			afterApproval := extractAgain("第三条独立讨论仍然要求先审阅再发布")
			if afterApproval.Base.KnowledgeID != original.ID || afterApproval.Base.Knowledge != original.Revision || afterApproval.Base.Document != original.DocumentRevision {
				t.Fatal("real extraction failed to bind existing baseline", afterApproval)
			}
			merge(afterApproval)
			entries, err := service.Entries(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, DomainID: d.ID})
			if err != nil || len(entries) != 1 || entries[0].Revision != original.Revision || entries[0].DocumentRevision != original.DocumentRevision || entries[0].Content.Evidence != original.Content.Evidence {
				t.Fatal("duplicate changed canonical knowledge", entries, err)
			}
			var citations []string
			for _, source := range entries[0].Sources {
				citations = append(citations, source.MessageIDs...)
			}
			if len(citations) != 3 {
				t.Fatal("independent sources were not appended", citations)
			}
			skills, err := service.Skills(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, DomainID: d.ID})
			if err != nil || len(skills) != 1 || skills[0].ID != originalSkill.ID || skills[0].Revision != originalSkill.Revision {
				t.Fatal("duplicate created or revised a Skill", skills, err)
			}
			// Quiet trigger requires explicit opt-in, the recorded authorizer, and ten silent minutes.
			// 安静窗口触发要求显式开启、记录授权人并静默十分钟。
			if _, e = service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "quiet"}); e == nil {
				t.Fatal("quiet trigger admitted without window opt-in")
			}
			if _, e = service.ConfigureQuietWindow(f.ctx, knowledge.QuietWindowCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Enabled: true, ExpectedVersion: 1}); e != nil {
				t.Fatal(e)
			}
			if _, e = service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: owner, GroupID: group.ID, Trigger: "quiet"}); e == nil {
				t.Fatal("quiet trigger admitted before ten silent minutes")
			}
			// A new human message resets the boundary; the scan still finds the due window later.
			// 新人类消息重置边界；扫描仍会在到期后发现窗口。
			second, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: group.ID, Body: "最新人类消息重置安静窗口边界"})
			if e != nil {
				t.Fatal(e)
			}
			// The persistent scan finds due windows without any browser session.
			// 持久扫描不依赖浏览器会话即可发现到期窗口。
			if e = service.ScanQuietWindows(f.ctx, time.Now().Add(11*time.Minute)); e != nil {
				t.Fatal(e)
			}
			records, e = service.Extractions(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: group.ID})
			if e != nil || len(records) != 4 {
				t.Fatal("due quiet extraction missing", len(records), e)
			}
			// Records are listed newest first; locate the quiet record by trigger.
			// 记录按时间倒序返回，按触发方式定位安静窗口记录。
			quiet := records[0]
			if quiet.Trigger != "quiet" {
				quiet = records[1]
			}
			if quiet.Trigger != "quiet" || quiet.After != 3 || quiet.Through != second.Sequence {
				t.Fatal("quiet extraction range is wrong", quiet)
			}
			// A due group after a full page of idle windows must still be scanned.
			// 一整页空闲窗口之后的到期群仍必须得到扫描。
			lastGroup := ""
			for i := 0; i < 101; i++ {
				g, e := chats.SaveGroup(f.ctx, chat.GroupCommand{ActorID: owner, OrganizationID: org, Name: "Idle quiet window", Participants: []chat.Participant{{Kind: "human", ID: owner}}})
				if e != nil {
					t.Fatal(e)
				}
				if _, e = service.ConfigureQuietWindow(f.ctx, knowledge.QuietWindowCommand{ActorID: owner, OrganizationID: org, GroupID: g.ID, Enabled: true, ExpectedVersion: 1}); e != nil {
					t.Fatal(e)
				}
				if strings.Compare(g.ID, lastGroup) > 0 {
					lastGroup = g.ID
				}
			}
			lateMessage, e := chats.Send(f.ctx, chat.MessageCommand{ActorID: owner, OrganizationID: org, GroupID: lastGroup, Body: "Process later pages too."})
			if e != nil {
				t.Fatal(e)
			}
			if e = service.ScanQuietWindows(f.ctx, time.Now().Add(11*time.Minute)); e != nil {
				t.Fatal(e)
			}
			lateRows, e := service.Extractions(f.ctx, knowledge.Query{ActorID: owner, OrganizationID: org, ID: lastGroup, Limit: 10})
			if e != nil || len(lateRows) != 1 || lateRows[0].Status != "queued" || len(lateRows[0].MessageIDs) != 1 || lateRows[0].MessageIDs[0] != lateMessage.ID {
				t.Fatal("later enabled window was starved", lateRows, e)
			}
		})
	}
}
