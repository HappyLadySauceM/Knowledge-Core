package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	chat "github.com/HappyLadySauceM/Knowledge-Core/internal/collaboration/application"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	knowledge "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/application"
	contracts "github.com/HappyLadySauceM/Knowledge-Core/internal/knowledge/contracts"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
)

type automaticRollbackExtractions struct{ contracts.Extractions }

func (r automaticRollbackExtractions) CompleteExtraction(ctx context.Context, c contracts.ExtractionContext, run, status, reason, output string) (contracts.ExtractionOutcome, error) {
	out, err := r.Extractions.CompleteExtraction(ctx, c, run, status, reason, output)
	if err != nil {
		return out, err
	}
	return out, errors.New("automatic final audit unavailable")
}

type automaticRollbackWork struct{ base execution.UnitOfWork }

func (w automaticRollbackWork) Within(ctx context.Context, fn func(execution.Transaction) error) error {
	return w.base.Within(ctx, func(tx execution.Transaction) error {
		tx.Extractions = automaticRollbackExtractions{tx.Extractions}
		return fn(tx)
	})
}

func TestExtractionAutomaticPoliciesKeepCanonicalEvidenceAndAtomicWrites(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		for _, scenario := range []struct {
			name, policy                      string
			inference, rollback, unauthorized bool
		}{
			{name: "default-review", policy: "review"},
			{name: "knowledge-only", policy: "knowledge"},
			{name: "knowledge-and-skill", policy: "automatic"},
			{name: "inferred-conclusion-stays-pending", policy: "automatic", inference: true},
			{name: "original-human-lacks-maintainer-authority", policy: "automatic", unauthorized: true},
			{name: "final-failure-rolls-everything-back", policy: "automatic", rollback: true},
		} {
			t.Run(backend+"/"+scenario.name, func(t *testing.T) {
				f := organizationFixture(t, backend)
				org, owner := organizationOwner(t, f)
				initiator := owner
				participants := []chat.Participant{{ID: owner, Kind: "human"}}
				if scenario.unauthorized {
					initiator = string(f.account(t, "non-maintainer@example.com").Snapshot().ID)
					membership, err := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), initiator, orgdomain.RoleMember)
					if err != nil {
						t.Fatal(err)
					}
					if err = f.orgs.InsertMembership(f.ctx, membership); err != nil {
						t.Fatal(err)
					}
					participants = append(participants, chat.Participant{ID: initiator, Kind: "human"})
				}
				const body = "只执行人类明确委托的动作。"
				messageID := ""
				upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					conclusion := body
					if scenario.inference {
						conclusion = "模型新增的未证明结论。"
					}
					payload, _ := json.Marshal(map[string]any{"candidates": []any{map[string]any{
						"domain": "Canonical policy", "change": "new", "reason": "Exact source quotation", "message_ids": []string{messageID},
						"content": map[string]any{"conclusion": conclusion, "evidence": body, "scope": "Canonical policy", "example": body, "questions": []string{}, "fragments": []any{}},
					}}})
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": string(payload)}, "finish_reason": "stop"}}})
				}))
				defer upstream.Close()
				policy, _ := agentinfra.NewPolicy([]string{upstream.URL})
				keys, _ := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
				models := agentinfra.NewModels(policy)
				agents := agent.New(assembly.NewAgentWork(f.db, nil), keys, models, policy)
				connection, err := agents.SaveConnection(f.ctx, agent.ConnectionCommand{OrganizationID: org, ActorID: owner, Name: "Policy model", Protocol: "openai", BaseURL: upstream.URL, Models: []string{"policy-model"}, APIKey: "isolated-policy-key"})
				if err != nil {
					t.Fatal(err)
				}
				actor, err := agents.SaveAgent(f.ctx, agent.AgentCommand{OrganizationID: org, ActorID: owner, Name: "Policy extractor", Duty: "Extract source statements", Prompt: "Return fixed evidence only", ConnectionID: connection.ID, Model: "policy-model", Enabled: true})
				if err != nil {
					t.Fatal(err)
				}
				service := knowledge.New(assembly.NewKnowledgeWork(f.db, nil, 20))
				domain, err := service.SaveDomain(f.ctx, knowledge.DomainCommand{OrganizationID: org, ActorID: owner, Name: "Canonical policy", Description: "Only canonical verbatim first statements", Policy: scenario.policy, Maintainers: []string{owner}})
				if err != nil {
					t.Fatal(err)
				}
				chats := chat.New(assembly.NewCollaborationWork(f.db, nil))
				group, err := chats.SaveGroup(f.ctx, chat.GroupCommand{OrganizationID: org, ActorID: owner, Name: "Canonical source", Participants: participants})
				if err != nil {
					t.Fatal(err)
				}
				message, err := chats.Send(f.ctx, chat.MessageCommand{OrganizationID: org, ActorID: initiator, GroupID: group.ID, Body: body})
				if err != nil {
					t.Fatal(err)
				}
				messageID = message.ID
				if _, err = service.ConfigureExtraction(f.ctx, knowledge.ExtractionConfigurationCommand{OrganizationID: org, ActorID: owner, AgentID: actor.ID, ExpectedVersion: 1}); err != nil {
					t.Fatal(err)
				}
				record, err := service.RequestExtraction(f.ctx, knowledge.ExtractionCommand{OrganizationID: org, ActorID: initiator, GroupID: group.ID, Trigger: "manual"})
				if err != nil {
					t.Fatal(err)
				}
				blobs := mediaBytes(t, "local")
				defer blobs.Close()
				mediaLimits := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
				var work execution.UnitOfWork = assembly.NewExecutionWork(f.db, nil, blobs, mediaLimits)
				if scenario.rollback {
					work = automaticRollbackWork{base: work}
				}
				limits := execution.Limits{Capacity: 20, Concurrency: 2, Lease: 3 * time.Second, Timeout: time.Minute}
				files, err := media.New(assembly.NewMediaWork(f.db, nil), blobs, mediaLimits)
				if err != nil {
					t.Fatal(err)
				}
				worker, err := execution.New(work, agentinfra.NewRuntime(assembly.NewAgentWork(f.db, nil), keys, models), files, limits)
				if err != nil {
					t.Fatal(err)
				}
				ran, runErr := worker.ProcessOne(f.ctx, "automatic-worker")
				if !ran || (runErr != nil) != scenario.rollback {
					t.Fatal("automatic worker outcome", ran, runErr)
				}
				candidates, err := service.Candidates(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, DomainID: domain.ID})
				if err != nil {
					t.Fatal(err)
				}
				entries, err := service.Entries(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, DomainID: domain.ID})
				if err != nil {
					t.Fatal(err)
				}
				skills, err := service.Skills(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, DomainID: domain.ID})
				if err != nil {
					t.Fatal(err)
				}
				if scenario.rollback {
					if len(candidates) != 0 || len(entries) != 0 || len(skills) != 0 {
						t.Fatal("failed finalization left partial knowledge", candidates, entries, skills)
					}
					current, err := service.Extraction(f.ctx, knowledge.Query{OrganizationID: org, ActorID: owner, ID: record.ID})
					if err != nil || current.Status != "queued" || len(current.CandidateIDs) != 0 {
						t.Fatal("failed finalization advanced cursor/state", current, err)
					}
					return
				}
				if len(candidates) != 1 {
					t.Fatal("candidate missing", candidates)
				}
				c := candidates[0]
				apply := scenario.policy != "review" && !scenario.inference && !scenario.unauthorized
				if !apply {
					if c.Status != "pending" || c.Applied.Knowledge != 0 || len(entries) != 0 || len(skills) != 0 {
						t.Fatal("unproven candidate applied", c, entries, skills)
					}
					return
				}
				if len(entries) != 1 || c.Applied.Knowledge != 1 {
					t.Fatal("eligible knowledge not applied", c, entries)
				}
				articleService := content.New(assembly.NewContentWork(f.db, nil), nil)
				article, err := articleService.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: entries[0].DocumentID})
				if err != nil || article.PublishedRevision != 0 || article.Visibility != "private" {
					t.Fatal("automatic knowledge became public", article, err)
				}
				if scenario.policy == "automatic" {
					if c.Status != "accepted" || c.Applied.Skill != 1 || len(skills) != 1 {
						t.Fatal("automatic Skill was not atomically created", c, skills)
					}
				} else {
					if c.Status != "pending" || c.Applied.Skill != 0 || len(skills) != 0 {
						t.Fatal("knowledge-only policy applied Skill", c, skills)
					}
					if _, err = service.Approve(f.ctx, knowledge.ReviewCommand{OrganizationID: org, ActorID: owner, ID: c.ID, ExpectedVersion: c.Version, WithSkill: true}); err != nil {
						t.Fatal(err)
					}
					later, err := articleService.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: entries[0].DocumentID})
					if err != nil || later.Revision != article.Revision {
						t.Fatal("delayed Skill rewrote knowledge", later, err)
					}
				}
			})
		}
	}
}
