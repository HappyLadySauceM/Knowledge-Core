package assembly_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/HappyLadySauceM/Knowledge-Core/cmd/app/assembly"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/application"
	runtime "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	agentinfra "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/infrastructure"
	content "github.com/HappyLadySauceM/Knowledge-Core/internal/content/application"
	execution "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/application"
	domain "github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/application"
	mediainfra "github.com/HappyLadySauceM/Knowledge-Core/internal/media/infrastructure"
	organization "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/application"
	orgdomain "github.com/HappyLadySauceM/Knowledge-Core/internal/organization/domain"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type executionEngineFunc func(context.Context, runtime.RuntimeInput) (string, error)

func (f executionEngineFunc) Execute(ctx context.Context, in runtime.RuntimeInput) (string, error) {
	return f(ctx, in)
}

type executionFailAudit struct {
	execution.AuditWriter
	fail *atomic.Bool
}

func (a executionFailAudit) Record(ctx context.Context, org, actor, action, target string) error {
	if a.fail.Load() && (strings.HasPrefix(action, "execution.tool.") || action == "execution.attachment.import") {
		return errors.New("operation audit failure")
	}
	return a.AuditWriter.Record(ctx, org, actor, action, target)
}

type executionFailWork struct {
	execution.UnitOfWork
	fail *atomic.Bool
}

func (w executionFailWork) Within(ctx context.Context, fn func(execution.Transaction) error) error {
	return w.UnitOfWork.Within(ctx, func(tx execution.Transaction) error { tx.Audit = executionFailAudit{tx.Audit, w.fail}; return fn(tx) })
}
func TestExecutionAtomicOperationsCancellationLeaseAndCapacity(t *testing.T) {
	for _, backend := range []string{"sqlite", "postgres"} {
		t.Run(backend, func(t *testing.T) {
			f := organizationFixture(t, backend)
			org, owner := organizationOwner(t, f)
			keys, _ := agentinfra.NewCredentials(base64.StdEncoding.EncodeToString(make([]byte, 32)))
			policy, _ := agentinfra.NewPolicy(nil)
			agents := agent.New(assembly.NewAgentWork(f.db, nil), keys, agentinfra.NewModels(policy), policy)
			connection, e := agents.SaveConnection(f.ctx, agent.ConnectionCommand{ActorID: owner, OrganizationID: org, Name: "model", Protocol: "openai", BaseURL: "https://example.com/v1", Models: []string{"m"}, APIKey: "key"})
			if e != nil {
				t.Fatal(e)
			}
			a, e := agents.SaveAgent(f.ctx, agent.AgentCommand{ActorID: owner, OrganizationID: org, Name: "Writer", Prompt: "Stay within explicit targets", ConnectionID: connection.ID, Model: "m", Enabled: true})
			if e != nil {
				t.Fatal(e)
			}
			blobs, e := mediainfra.NewLocalBytes(t.TempDir())
			if e != nil {
				t.Fatal(e)
			}
			defer blobs.Close()
			ml := media.Limits{MaxFileBytes: 1 << 20, QuotaBytes: 100 << 20, UploadTimeout: time.Minute}
			mediaService, e := media.New(assembly.NewMediaWork(f.db, nil), blobs, ml)
			if e != nil {
				t.Fatal(e)
			}
			work := assembly.NewExecutionWork(f.db, nil, blobs, ml)
			limits := execution.Limits{Concurrency: 2, Capacity: 20, Lease: 3 * time.Second, Timeout: time.Minute}
			docs := content.New(assembly.NewContentWork(f.db, nil), nil)
			newDoc := func(title string) content.ArticleView {
				v, e := docs.Create(f.ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, Title: title, Slug: "doc-" + schemaID(t), Body: "original", Visibility: "private"})
				if e != nil {
					t.Fatal(e)
				}
				return v
			}
			newService := func(engine executionEngineFunc, w execution.UnitOfWork) *execution.Service {
				s, e := execution.New(w, engine, mediaService, limits)
				if e != nil {
					t.Fatal(e)
				}
				return s
			}
			command := func(doc content.ArticleView) execution.TaskCommand {
				return execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Write draft", Instruction: "Update only the selected draft", Delegation: execution.Delegation{Kind: "document", Action: "edit", Mode: "edit", Targets: []string{doc.ID}}}
			}
			t.Run("business operation and audit rollback then idempotent retry", func(t *testing.T) {
				doc := newDoc("atomic")
				var fail atomic.Bool
				engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					raw := fmt.Sprintf(`{"id":%q,"body":"generated","category":"Tasks","tags":["safe"]}`, doc.ID)
					result, e := in.Executor.Invoke(ctx, "write_document", "stable-operation", raw)
					if e != nil {
						return "generated", e
					}
					again, e := in.Executor.Invoke(ctx, "write_document", "stable-operation", raw)
					if e != nil || again != result {
						return "", errors.New("operation replay changed result")
					}
					if _, e = in.Executor.Invoke(ctx, "write_document", "different-arguments", fmt.Sprintf(`{"id":%q,"body":"second write"}`, doc.ID)); !errors.Is(e, execution.ErrConflict) {
						return "", errors.New("second target write accepted")
					}
					return "saved", nil
				})
				service := newService(engine, executionFailWork{work, &fail})
				task, e := service.Create(f.ctx, command(doc))
				if e != nil {
					t.Fatal(e)
				}
				fail.Store(true)
				if ran, e := service.ProcessOne(f.ctx, "worker-a"); !ran || e != nil {
					t.Fatal(ran, e)
				}
				current, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: doc.ID})
				if e != nil || current.Body != "original" || current.Revision != 1 {
					t.Fatal("audit failure partially saved", current, e)
				}
				state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "failed" || len(state.Latest.Operations) != 0 {
					t.Fatal("operation audit rollback", state, e)
				}
				fail.Store(false)
				retry, e := service.Retry(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || retry.Number != 2 {
					t.Fatal(e)
				}
				if ran, e := service.ProcessOne(f.ctx, "worker-b"); !ran || e != nil {
					t.Fatal(e)
				}
				state, e = service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "succeeded" || len(state.Latest.Operations) != 1 {
					t.Fatal(state, e)
				}
				current, e = docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: doc.ID})
				if e != nil || current.Revision != 2 || current.Body != "generated" {
					t.Fatal("duplicate business effect", current, e)
				}
			})
			t.Run("cancellation fences late worker and preserves already committed output", func(t *testing.T) {
				for _, commitFirst := range []bool{false, true} {
					doc := newDoc(fmt.Sprintf("cancel-%t", commitFirst))
					started := make(chan struct{})
					release := make(chan struct{})
					toolError := make(chan error, 1)
					engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
						raw := fmt.Sprintf(`{"id":%q,"body":"committed before cancel"}`, doc.ID)
						if commitFirst {
							if _, e := in.Executor.Invoke(ctx, "write_document", "commit", raw); e != nil {
								return "", e
							}
						}
						close(started)
						<-release
						_, e := in.Executor.Invoke(ctx, "write_document", "late", raw)
						toolError <- e
						return "late output", e
					})
					service := newService(engine, work)
					task, e := service.Create(f.ctx, command(doc))
					if e != nil {
						t.Fatal(e)
					}
					finished := make(chan error, 1)
					go func() { _, e := service.ProcessOne(f.ctx, "cancel-worker"); finished <- e }()
					select {
					case <-started:
					case <-time.After(5 * time.Second):
						t.Fatal("worker did not reach cancellation point")
					}
					cancelled, e := service.Cancel(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.Latest.ID})
					if e != nil || cancelled.Status != "cancelled" {
						t.Fatal(e)
					}
					close(release)
					select {
					case e := <-finished:
						if e != nil {
							t.Fatal(e)
						}
					case <-time.After(5 * time.Second):
						t.Fatal("late worker did not stop")
					}
					if e := <-toolError; e == nil {
						t.Fatal("canceled worker submitted")
					}
					current, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: doc.ID})
					want := int64(1)
					if commitFirst {
						want = 2
					}
					if e != nil || current.Revision != want {
						t.Fatal("cancel falsely rolled back or late committed", current, e)
					}
					read, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
					if e != nil || len(read.Latest.Operations) != int(want-1) {
						t.Fatal("committed result disappeared", e)
					}
				}
			})
			t.Run("expired lease retains operation and never reruns automatically", func(t *testing.T) {
				doc := newDoc("expired")
				started := make(chan struct{})
				release := make(chan struct{})
				engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					_, e := in.Executor.Invoke(ctx, "write_document", "before-crash", fmt.Sprintf(`{"id":%q,"body":"saved before crash"}`, doc.ID))
					if e != nil {
						return "", e
					}
					close(started)
					<-release
					_, e = in.Executor.Invoke(ctx, "write_document", "late", fmt.Sprintf(`{"id":%q,"body":"late"}`, doc.ID))
					return "", e
				})
				service := newService(engine, work)
				task, e := service.Create(f.ctx, command(doc))
				if e != nil {
					t.Fatal(e)
				}
				finished := make(chan error, 1)
				go func() { _, e := service.ProcessOne(f.ctx, "abandoned"); finished <- e }()
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					t.Fatal("no committed operation")
				}
				e = work.Within(f.ctx, func(tx execution.Transaction) error {
					if e := tx.Store.LockQueue(f.ctx); e != nil {
						return e
					}
					r, e := tx.Store.Run(f.ctx, org, task.Latest.ID)
					if e != nil {
						return e
					}
					state := r.Run.Snapshot()
					state.LeaseUntil = time.Now().Add(-time.Second)
					expired, e := domain.RestoreRun(state)
					if e != nil {
						return e
					}
					return tx.Store.SaveRun(f.ctx, expired, state.Fence)
				})
				if e != nil {
					t.Fatal(e)
				}
				if ran, e := service.ProcessOne(f.ctx, "recovery"); ran || e != nil {
					t.Fatal("expired run was replayed", ran, e)
				}
				close(release)
				select {
				case e := <-finished:
					if e != nil {
						t.Fatal(e)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("old worker stuck")
				}
				state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "failed" || len(state.Latest.Operations) != 1 || !strings.Contains(state.Latest.Failure, "lease expired") {
					t.Fatal("recovery lost durable result", state, e)
				}
			})
			t.Run("schedule point dedup and pause leaves admitted run intact", func(t *testing.T) {
				doc := newDoc("schedule")
				service := newService(func(context.Context, runtime.RuntimeInput) (string, error) { return "no operation", nil }, work)
				schedule, e := service.CreateSchedule(f.ctx, execution.ScheduleCommand{Task: command(doc), Timing: execution.Timing{Kind: "once", At: time.Now().Add(time.Minute)}})
				if e != nil {
					t.Fatal(e)
				}
				var raw string
				if e = f.db.Table("execution_schedules").Where("id = ?", schedule.ID).Select("data").Scan(&raw).Error; e != nil {
					t.Fatal(e)
				}
				var state domain.ScheduleState
				if e = json.Unmarshal([]byte(raw), &state); e != nil {
					t.Fatal(e)
				}
				state.NextAt = time.Now().Add(-time.Second).UTC()
				state.Timing.At = state.NextAt
				b, _ := json.Marshal(state)
				if e = f.db.Table("execution_schedules").Where("id = ?", schedule.ID).Updates(map[string]any{"data": string(b), "next_at": state.NextAt}).Error; e != nil {
					t.Fatal(e)
				}
				var wg sync.WaitGroup
				errs := make(chan error, 2)
				for range 2 {
					wg.Go(func() { errs <- service.Tick(f.ctx) })
				}
				wg.Wait()
				close(errs)
				for e := range errs {
					if e != nil {
						t.Fatal(e)
					}
				}
				triggers, e := service.ScheduleTriggers(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: schedule.ID})
				if e != nil || len(triggers) != 1 || triggers[0].Outcome != "queued" {
					t.Fatal(triggers, e)
				}
				daily, e := service.CreateSchedule(f.ctx, execution.ScheduleCommand{Task: command(doc), Timing: execution.Timing{Kind: "daily", Clock: "12:00"}})
				if e != nil {
					t.Fatal(e)
				}
				if _, e = service.UpdateSchedule(f.ctx, execution.ScheduleMutation{ActorID: owner, OrganizationID: org, ID: daily.ID, Action: "pause", ExpectedVersion: daily.Version}); e != nil {
					t.Fatal(e)
				}
				if _, e = service.Cancel(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: triggers[0].RunID}); e != nil {
					t.Fatal("queued scheduled run disappeared", e)
				}
			})
			t.Run("generated attachment stages bytes and delegated delete releases only its own reference", func(t *testing.T) {
				engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					_, e := in.Executor.Invoke(ctx, "mutate_asset", "generate", `{"name":"result.md","text":"# UTF-8 产物"}`)
					return "generated", e
				})
				service := newService(engine, work)
				task, e := service.Create(f.ctx, execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Generate file", Instruction: "Create one Markdown file", Delegation: execution.Delegation{Kind: "attachment", Action: "generate"}})
				if e != nil {
					t.Fatal(e)
				}
				if ran, e := service.ProcessOne(f.ctx, "asset-generator"); !ran || e != nil {
					t.Fatal(e)
				}
				state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "succeeded" || len(state.Latest.Operations) != 1 {
					t.Fatal(state, e)
				}
				if state.Latest.Operations[0].TargetID != "" {
					t.Fatal("generation silently imported an attachment")
				}
				q := execution.Query{ActorID: owner, OrganizationID: org, ID: state.Latest.ID}
				var importFailure atomic.Bool
				importFailure.Store(true)
				broken := newService(engine, executionFailWork{work, &importFailure})
				if _, e = broken.ImportAttachment(f.ctx, q, "generate"); e == nil {
					t.Fatal("failed import audit committed")
				}
				imported, e := service.ImportAttachment(f.ctx, q, "generate")
				if e != nil {
					t.Fatal(e)
				}
				again, e := service.ImportAttachment(f.ctx, q, "generate")
				if e != nil || again.ID != imported.ID {
					t.Fatal("import was not idempotent", e)
				}
				assetID := imported.ID
				file, e := mediaService.Get(f.ctx, owner, org, assetID)
				if e != nil || file.Name != "result.md" {
					t.Fatal(file, e)
				}
				deleteEngine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					_, e := in.Executor.Invoke(ctx, "mutate_asset", "delete", fmt.Sprintf(`{"id":%q}`, assetID))
					return "deleted", e
				})
				deleter := newService(deleteEngine, work)
				deletion, e := deleter.Create(f.ctx, execution.TaskCommand{ActorID: owner, OrganizationID: org, AgentID: a.ID, Title: "Delete file", Instruction: "Delete only the selected file", Delegation: execution.Delegation{Kind: "attachment", Action: "delete", Targets: []string{assetID}}})
				if e != nil {
					t.Fatal(e)
				}
				if ran, e := deleter.ProcessOne(f.ctx, "asset-deleter"); !ran || e != nil {
					t.Fatal(e)
				}
				state, e = deleter.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: deletion.ID})
				if e != nil || state.Latest.Status != "succeeded" {
					t.Fatal("deleted result hidden", state, e)
				}
				if _, e = mediaService.Get(f.ctx, owner, org, assetID); !errors.Is(e, media.ErrNotFound) {
					t.Fatal("file not deleted", e)
				}
			})
			t.Run("target conflict retains generated arguments and explicit publish is separate", func(t *testing.T) {
				doc := newDoc("conflict")
				engine := executionEngineFunc(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					if _, e := docs.Revise(ctx, content.ArticleCommand{ActorID: owner, OrganizationID: org, ID: doc.ID, Title: doc.Title, Slug: doc.Slug, Body: "human intervened", Visibility: "private", ExpectedRevision: doc.Revision}); e != nil {
						return "", e
					}
					_, e := in.Executor.Invoke(ctx, "write_document", "conflict", fmt.Sprintf(`{"id":%q,"body":"generated before conflict"}`, doc.ID))
					return "candidate retained", e
				})
				service := newService(engine, work)
				task, e := service.Create(f.ctx, command(doc))
				if e != nil {
					t.Fatal(e)
				}
				if ran, e := service.ProcessOne(f.ctx, "conflict"); !ran || e != nil {
					t.Fatal(e)
				}
				state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "conflicted" || len(state.Latest.Artifacts) != 1 || !strings.Contains(state.Latest.Artifacts[0].Arguments, "generated before conflict") {
					t.Fatal("lost conflict candidate", state, e)
				}
				publishing := newDoc("publish")
				publisher := newService(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					if _, e := in.Executor.Invoke(ctx, "write_document", "save", fmt.Sprintf(`{"id":%q,"body":"explicitly published"}`, publishing.ID)); e != nil {
						return "", e
					}
					_, e := in.Executor.Invoke(ctx, "publish_document", "publish", fmt.Sprintf(`{"id":%q}`, publishing.ID))
					return "published", e
				}, work)
				c := command(publishing)
				c.Delegation.Mode = "publish"
				task, e = publisher.Create(f.ctx, c)
				if e != nil {
					t.Fatal(e)
				}
				if ran, e := publisher.ProcessOne(f.ctx, "publisher"); !ran || e != nil {
					t.Fatal(e)
				}
				state, e = publisher.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "succeeded" || len(state.Latest.Operations) != 2 {
					t.Fatal(state, e)
				}
				saved, e := docs.Get(f.ctx, content.ArticleQuery{ActorID: owner, OrganizationID: org, ID: publishing.ID})
				if e != nil || saved.PublishedRevision != 2 {
					t.Fatal("explicit publication missing", saved, e)
				}
			})
			t.Run("administrator retry never replaces revoked original authority", func(t *testing.T) {
				account := f.account(t, "revoked-executor@example.com")
				actor := string(account.Snapshot().ID)
				membership, e := orgdomain.NewMembership(orgdomain.MembershipID(schemaID(t)), orgdomain.OrganizationID(org), actor, orgdomain.RoleMember)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.orgs.InsertMembership(f.ctx, membership); e != nil {
					t.Fatal(e)
				}
				doc, e := docs.Create(f.ctx, content.ArticleCommand{ActorID: actor, OrganizationID: org, Title: "Member owned", Slug: "member-owned", Body: "original", Visibility: "organization"})
				if e != nil {
					t.Fatal(e)
				}
				var called atomic.Bool
				service := newService(func(context.Context, runtime.RuntimeInput) (string, error) { called.Store(true); return "", nil }, work)
				c := command(doc)
				c.ActorID = actor
				task, e := service.Create(f.ctx, c)
				if e != nil {
					t.Fatal(e)
				}
				if e = f.organization.UpdateMember(f.ctx, organization.MemberCommand{ActorID: owner, OrganizationID: org, MembershipID: string(membership.Snapshot().ID), Role: "member", Status: "suspended"}); e != nil {
					t.Fatal(e)
				}
				if ran, e := service.ProcessOne(f.ctx, "revoked-worker"); ran || e != nil {
					t.Fatal(ran, e)
				}
				state, e := service.Get(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID})
				if e != nil || state.Latest.Status != "blocked" || called.Load() {
					t.Fatal("revoked principal executed", state, e)
				}
				if _, e = service.Retry(f.ctx, execution.Query{ActorID: owner, OrganizationID: org, ID: task.ID}); e == nil {
					t.Fatal("administrator elevated original authority")
				}
			})
			t.Run("SQL due and expiry comparisons use instants across time zones", func(t *testing.T) {
				doc := newDoc("timezone")
				service := newService(func(ctx context.Context, in runtime.RuntimeInput) (string, error) {
					e := work.Within(ctx, func(tx execution.Transaction) error {
						fresh, e := tx.Store.Expired(ctx, time.Now().In(time.FixedZone("plus8", 8*3600)), 20)
						if e != nil {
							return e
						}
						for _, r := range fresh {
							if r.Run.Snapshot().ID == in.RunID {
								return errors.New("future lease selected as expired")
							}
						}
						expired, e := tx.Store.Expired(ctx, time.Now().Add(2*time.Minute).In(time.FixedZone("minus7", -7*3600)), 20)
						if e != nil {
							return e
						}
						found := false
						for _, r := range expired {
							found = found || r.Run.Snapshot().ID == in.RunID
						}
						if !found {
							return errors.New("expired lease hidden by local timezone")
						}
						return nil
					})
					if e != nil {
						t.Error(e)
						return "", e
					}
					_, e = in.Executor.Invoke(ctx, "write_document", "timezone", fmt.Sprintf(`{"id":%q,"body":"timezone safe"}`, doc.ID))
					return "saved", e
				}, work)
				if _, e := service.Create(f.ctx, command(doc)); e != nil {
					t.Fatal(e)
				}
				if _, e := service.ProcessOne(f.ctx, "timezone-worker"); e != nil {
					t.Fatal(e)
				}
				plan, e := service.CreateSchedule(f.ctx, execution.ScheduleCommand{Task: command(doc), Timing: execution.Timing{Kind: "once", At: time.Now().Add(time.Minute)}})
				if e != nil {
					t.Fatal(e)
				}
				if e = work.Within(f.ctx, func(tx execution.Transaction) error {
					early, e := tx.Store.DueSchedules(f.ctx, time.Now().In(time.FixedZone("plus8", 8*3600)), 50)
					if e != nil {
						return e
					}
					for _, v := range early {
						if v.Snapshot().ID == plan.ID {
							return errors.New("future schedule selected as due")
						}
					}
					due, e := tx.Store.DueSchedules(f.ctx, time.Now().Add(2*time.Minute).In(time.FixedZone("minus7", -7*3600)), 50)
					if e != nil {
						return e
					}
					for _, v := range due {
						if v.Snapshot().ID == plan.ID {
							return nil
						}
					}
					return errors.New("due schedule hidden by local timezone")
				}); e != nil {
					t.Fatal(e)
				}
			})
			t.Run("atomic deployment admission capacity", func(t *testing.T) {
				doc := newDoc("capacity")
				service := newService(func(context.Context, runtime.RuntimeInput) (string, error) { return "", nil }, work)
				var wg sync.WaitGroup
				errs := make(chan error, 21)
				for range 21 {
					wg.Go(func() { _, e := service.Create(f.ctx, command(doc)); errs <- e })
				}
				wg.Wait()
				close(errs)
				accepted, rejected := 0, 0
				for e := range errs {
					if e == nil {
						accepted++
					} else if errors.Is(e, execution.ErrCapacity) {
						rejected++
					} else {
						t.Fatal(e)
					}
				}
				if accepted != 20 || rejected != 1 {
					t.Fatal("non-atomic capacity", accepted, rejected)
				}
			})
		})
	}
}
