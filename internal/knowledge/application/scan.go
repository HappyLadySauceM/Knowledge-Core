package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	agent "github.com/HappyLadySauceM/Knowledge-Core/internal/agent/contracts"
)

// RunExtractionScan persistently requests due quiet-window extractions without any browser session.
// RunExtractionScan 持续为到期安静窗口发起提炼，不依赖浏览器会话存活。
func (s *Service) RunExtractionScan(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		if e := s.ScanQuietWindows(ctx, time.Now()); e != nil && ctx.Err() == nil {
			log.ErrorContext(ctx, "knowledge quiet window scan failed", "error_class", scanFailureClass(e))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// ScanQuietWindows finds enabled quiet windows whose latest human message has been silent for ten minutes.
// ScanQuietWindows 查找最新人类消息已静默十分钟的开启窗口并发起提炼。
func (s *Service) ScanQuietWindows(ctx context.Context, now time.Time) error {
	// Visit every bounded page; an idle or invalid early group must not starve later groups.
	// 遍历所有有界分页，避免前面的空闲或失效群使后续群永久得不到处理。
	var firstError error
	for offset := 0; ; offset += 100 {
		windows, e := func() ([]QuietWindowCandidate, error) {
			var out []QuietWindowCandidate
			e := s.work.Within(ctx, func(tx Transaction) error {
				if tx.Store == nil || tx.Windows == nil {
					return ErrUnavailable
				}
				var err error
				out, err = tx.Store.DueQuietWindows(ctx, now, offset, 100)
				return err
			})
			return out, e
		}()
		if e != nil {
			return e
		}
		for _, w := range windows {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			// Each candidate is evaluated through the collaboration window contract inside its own transaction;
			// requestExtraction itself rejects windows that are not yet due, so the scan needs no foreign table access.
			// 每个候选都在独立事务中经协作窗口契约评估；requestExtraction 自身会拒绝未到期窗口，扫描不需要读外表。
			if _, e := s.requestExtraction(ctx, ExtractionCommand{OrganizationID: w.OrganizationID, ActorID: w.AuthorizerID, GroupID: w.GroupID, Trigger: "quiet"}, now); e != nil && !errors.Is(e, ErrConflict) && !errors.Is(e, ErrForbidden) {
				if firstError == nil {
					firstError = e
				}
			}
		}
		if len(windows) < 100 {
			return firstError
		}
	}
}

// QuietWindowCandidate is a discovered enabled window; the stored authorizer initiates the trigger.
// QuietWindowCandidate 为已发现的开启窗口；由记录的授权人发起触发。
type QuietWindowCandidate struct {
	OrganizationID, GroupID, AuthorizerID string
}

func scanFailureClass(e error) string {
	switch {
	case errors.Is(e, ErrForbidden):
		return "forbidden"
	case errors.Is(e, ErrConflict):
		return "conflict"
	case errors.Is(e, ErrUnavailable):
		return "unavailable"
	case errors.Is(e, agent.ErrForbidden):
		return "agent_forbidden"
	default:
		return "internal"
	}
}
