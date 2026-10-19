package application

import (
	"context"
	"log/slog"
	"time"
)

// RunMaintenance bounds each cleanup pass and stops independently of browser lifetimes.
// RunMaintenance 限制每轮清扫时间，并独立于浏览器生命周期停止。
func (s *Service) RunMaintenance(ctx context.Context, log *slog.Logger) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		sweep, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := s.Sweep(sweep)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Warn("attachment cleanup failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
