package scheduler

import (
	"context"
	"log/slog"
	"time"

	"github.com/foxymitya/inkbin/internal/store"
)

// Scheduler periodically publishes scheduled posts whose published_at has arrived.
type Scheduler struct {
	store    *store.Store
	interval time.Duration
	logger   *slog.Logger
	nowFn    func() time.Time
}

// New constructs a Scheduler with the given check interval (defaults to 30s if <= 0).
func New(st *store.Store, interval time.Duration, logger *slog.Logger) *Scheduler {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Scheduler{
		store:    st,
		interval: interval,
		logger:   logger,
		nowFn:    func() time.Time { return time.Now().UTC() },
	}
}

// Run executes an immediate check and then ticks until ctx is cancelled.
func (s *Scheduler) Run(ctx context.Context) {
	s.tick(ctx)

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) tick(ctx context.Context) {
	n, err := s.store.PublishDueScheduled(ctx, s.nowFn())
	if err != nil {
		if ctx.Err() == nil {
			s.logger.Error("publish scheduled posts failed", "err", err)
		}
	} else if n > 0 {
		s.logger.Info("published scheduled posts", "count", n)
	}

	if err := s.store.DeleteExpiredSessions(ctx); err != nil && ctx.Err() == nil {
		s.logger.Error("purge expired sessions failed", "err", err)
	}
}
