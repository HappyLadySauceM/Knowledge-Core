package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/execution/domain"
	media "github.com/HappyLadySauceM/Knowledge-Core/internal/media/contracts"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"log/slog"
	"sync"
	"time"
)

type lease struct {
	record RunRecord
	task   domain.Task
	worker string
	fence  int64
}

func validateRun(ctx context.Context, tx Transaction, r RunRecord, actor string) error {
	ops, e := tx.Store.Operations(ctx, r.Run.Snapshot().ID)
	if e != nil {
		return e
	}
	snapshot := r.Snapshot
	snapshot.Assets = append([]media.Asset(nil), snapshot.Assets...)
	deleted := map[string]bool{}
	for _, op := range ops {
		if op.TargetKind == "attachment" && op.Action == "delete" {
			deleted[op.TargetID] = true
		}
	}
	filtered := snapshot.Assets[:0]
	for _, file := range snapshot.Assets {
		if !deleted[file.ID] {
			filtered = append(filtered, file)
		}
	}
	snapshot.Assets = filtered
	return validate(ctx, tx, snapshot, actor)
}
func checkRun(ctx context.Context, tx Transaction, r RunRecord) error {
	if e := tx.Agents.CheckRuntime(ctx, r.Snapshot.Runtime); e != nil {
		return e
	}
	return validateRun(ctx, tx, r, r.Snapshot.Runtime.InitiatorID)
}
func (s *Service) claim(ctx context.Context, worker string) (out *lease, err error) {
	err = s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		now := s.now()
		expired, e := tx.Store.Expired(ctx, now, 20)
		if e != nil {
			return e
		}
		for _, r := range expired {
			v := r.Run.Snapshot()
			if _, e = tx.Store.Operations(ctx, v.ID); e != nil {
				return e
			}
			if e = r.Run.Expire(now); e != nil {
				return e
			}
			if e = tx.Store.SaveRun(ctx, r.Run, v.Fence); e != nil {
				return e
			}
			if _, e = extractionTerminal(ctx, tx, r, "failed", "lease expired; no automatic model replay", ""); e != nil {
				return e
			}
			if e = tx.AssetReferences.Remove(ctx, v.OrganizationID, "execution", v.ID); e != nil {
				return e
			}
		}
		active, _, e := tx.Store.Counts(ctx)
		if e != nil {
			return e
		}
		if active >= s.limits.Concurrency {
			return nil
		}
		rows, e := tx.Store.Queued(ctx, 20)
		if e != nil {
			return e
		}
		for _, r := range rows {
			v := r.Run.Snapshot()
			t, e := tx.Store.Task(ctx, v.OrganizationID, v.TaskID)
			if e != nil {
				return e
			}
			if e = r.Run.Start(worker, now, s.limits.Lease); e != nil {
				return e
			}
			if e = checkRun(ctx, tx, r); e != nil {
				status, reason := safeFailure(e)
				if e = r.Run.Finish(worker, r.Run.Snapshot().Fence, status, "", reason, now); e != nil {
					return e
				}
				if e = tx.Store.SaveRun(ctx, r.Run, v.Fence); e != nil {
					return e
				}
				if _, e = extractionTerminal(ctx, tx, r, status, reason, ""); e != nil {
					return e
				}
				continue
			}
			if e = tx.Store.SaveRun(ctx, r.Run, v.Fence); e != nil {
				return e
			}
			out = &lease{record: r, task: t, worker: worker, fence: r.Run.Snapshot().Fence}
			break
		}
		return nil
	})
	return
}
func (s *Service) renew(ctx context.Context, l lease) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		v := l.record.Run.Snapshot()
		r, e := tx.Store.Run(ctx, v.OrganizationID, v.ID)
		if e != nil {
			return e
		}
		if e = r.Run.CheckLease(l.worker, l.fence, s.now()); e != nil {
			return e
		}
		if e = checkRun(ctx, tx, r); e != nil {
			return e
		}
		if e = r.Run.Renew(l.worker, l.fence, s.now(), s.limits.Lease); e != nil {
			return e
		}
		return tx.Store.SaveRun(ctx, r.Run, l.fence)
	})
}
func (s *Service) finish(ctx context.Context, l lease, output string, cause error) error {
	return s.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		v := l.record.Run.Snapshot()
		r, e := tx.Store.Run(ctx, v.OrganizationID, v.ID)
		if e != nil {
			return e
		}
		if e = r.Run.CheckLease(l.worker, l.fence, s.now()); e != nil {
			return e
		}
		status, reason := "succeeded", ""
		if e = checkRun(ctx, tx, r); e != nil {
			cause = e
		}
		// Enforce the output budget before any message, candidate, or audit is committed.
		// 输出预算在任何消息、候选或审计提交之前执行。
		if len(output) > 512<<10 {
			output = ""
			if cause == nil {
				status, reason = "failed", "model output exceeded the execution budget"
			}
		}
		if cause != nil {
			status, reason = safeFailure(cause)
		} else {
			ops, e := tx.Store.Operations(ctx, v.ID)
			if e != nil {
				return e
			}
			if r.Snapshot.Reply != nil {
				if tx.Replies == nil {
					return ErrInvalid
				}
				if status == "succeeded" {
					if output == "" {
						status, reason = "failed", "model returned an empty output"
					} else if _, e = tx.Replies.CommitReply(ctx, *r.Snapshot.Reply, v.ID, output); e != nil {
						return e
					}
				}
			} else if r.Snapshot.Extraction == nil && !completed(l.task, ops) {
				status = "failed"
				reason = "model did not commit every explicitly delegated target/action"
			}
		}
		if r.Snapshot.Extraction != nil {
			outcome, e := extractionTerminal(ctx, tx, r, status, reason, output)
			if e != nil {
				return e
			}
			status, reason = outcome.Status, outcome.Reason
		}
		if e = r.Run.Finish(l.worker, l.fence, status, output, reason, s.now()); e != nil {
			return e
		}
		if e = tx.Store.SaveRun(ctx, r.Run, l.fence); e != nil {
			return e
		}
		if e = tx.AssetReferences.Remove(ctx, v.OrganizationID, "execution", v.ID); e != nil {
			return e
		}
		return tx.Audit.Record(ctx, v.OrganizationID, r.Snapshot.Runtime.InitiatorID, "execution.run."+status, v.ID)
	})
}

// ProcessOne claims SQL authority before calling a model; browser and process lifetimes are independent.
// ProcessOne 在调用模型前认领 SQL 授权；执行不依赖浏览器或单个进程的生命周期。
func (s *Service) ProcessOne(ctx context.Context, worker string) (bool, error) {
	l, e := s.claim(ctx, worker)
	if e != nil || l == nil {
		return false, e
	}
	runCtx, cancel := context.WithTimeout(ctx, s.limits.Timeout)
	defer cancel()
	var renewWG sync.WaitGroup
	renewWG.Go(func() {
		// Renew at a third of the lease, but never more often than once a second.
		// 以租约三分之一周期续租，但不高于每秒一次。
		interval := s.limits.Lease / 3
		if interval < time.Second {
			interval = time.Second
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-ticker.C:
				if e := s.renew(runCtx, *l); e != nil {
					cancel()
					return
				}
			}
		}
	})
	body, e := json.Marshal(struct {
		Delegation domain.DelegationState
		Resources  Snapshot
	}{l.task.Snapshot().Delegation, l.record.Snapshot})
	if e != nil {
		cancel()
		renewWG.Wait()
		return true, e
	}
	executor := &toolExecutor{service: s, lease: *l}
	input := agent.RuntimeInput{Guard: executor, Snapshot: l.record.Snapshot.Runtime, RunID: l.record.Run.Snapshot().ID, Instruction: l.task.Snapshot().Instruction, Context: string(body), Tools: definitions(l.task), Executor: executor, CheckPoints: &checkpoints{service: s, lease: *l}}
	output, cause := s.engine.Execute(runCtx, input)
	if cause == nil && runCtx.Err() != nil {
		cause = runCtx.Err()
	}
	cancel()
	renewWG.Wait()
	cleanupCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	if (l.record.Snapshot.Reply != nil || l.record.Snapshot.Extraction != nil) && output != "" {
		if captureErr := s.saveReplyOutput(cleanupCtx, *l, output); captureErr != nil && cause == nil {
			cause = captureErr
		}
	}
	e = s.finish(cleanupCtx, *l, output, cause)
	if errors.Is(e, ErrLease) {
		return true, nil
	}
	return true, e
}
func workerFailureClass(e error) string {
	for _, v := range []struct {
		err  error
		name string
	}{{ErrInvalid, "invalid"}, {ErrConflict, "conflict"}, {ErrLease, "lease"}, {ErrNotFound, "not_found"}, {ErrForbidden, "forbidden"}, {ErrCapacity, "capacity"}, {context.Canceled, "canceled"}, {context.DeadlineExceeded, "timeout"}} {
		if errors.Is(e, v.err) {
			return v.name
		}
	}
	return fmt.Sprintf("%T", e)
}
func (s *Service) Run(ctx context.Context, log *slog.Logger) {
	id, e := cryptoutil.NewID()
	if e != nil {
		log.ErrorContext(ctx, "execution worker identity unavailable")
		return
	}
	var wg sync.WaitGroup
	for i := int64(0); i < s.limits.Concurrency; i++ {
		worker := fmt.Sprintf("%s:%d", id, i)
		wg.Go(func() {
			for ctx.Err() == nil {
				worked, e := s.ProcessOne(ctx, worker)
				if e != nil {
					log.ErrorContext(ctx, "execution worker pass failed", "error_class", workerFailureClass(e))
				}
				if !worked || e != nil {
					timer := time.NewTimer(250 * time.Millisecond)
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
			}
		})
	}
	wg.Go(func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			if e := s.Tick(ctx); e != nil && ctx.Err() == nil {
				log.ErrorContext(ctx, "execution schedule pass failed", "error_class", workerFailureClass(e))
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	})
	wg.Wait()
}

type checkpoints struct {
	service *Service
	lease   lease
}

func (c *checkpoints) Get(ctx context.Context, id string) (out []byte, found bool, err error) {
	if id == "" || len(id) > 200 {
		return nil, false, ErrInvalid
	}
	err = c.service.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		v := c.lease.record.Run.Snapshot()
		r, e := tx.Store.Run(ctx, v.OrganizationID, v.ID)
		if e != nil {
			return e
		}
		if e = r.Run.CheckLease(c.lease.worker, c.lease.fence, c.service.now()); e != nil {
			return e
		}
		out, found, e = tx.Store.Checkpoint(ctx, v.ID, id)
		return e
	})
	return
}
func (c *checkpoints) Set(ctx context.Context, id string, data []byte) error {
	if id == "" || len(id) > 200 || len(data) > 2<<20 {
		return ErrInvalid
	}
	return c.service.work.Within(ctx, func(tx Transaction) error {
		if e := tx.Store.LockQueue(ctx); e != nil {
			return e
		}
		v := c.lease.record.Run.Snapshot()
		r, e := tx.Store.Run(ctx, v.OrganizationID, v.ID)
		if e != nil {
			return e
		}
		if e = r.Run.CheckLease(c.lease.worker, c.lease.fence, c.service.now()); e != nil {
			return e
		}
		if e = checkRun(ctx, tx, r); e != nil {
			return e
		}
		return tx.Store.SaveCheckpoint(ctx, v.ID, id, data)
	})
}
