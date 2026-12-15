package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/shwarjikhatang/paysplit/backend/internal/service"
)

// Config controls how often the background jobs run and how much history they
// look at. The defaults are deliberately conservative: a stale pay-in is only
// swept after two minutes so a normal webhook path always wins the race.
type Config struct {
	PayoutInterval    time.Duration // reconcile pending/retrying beneficiary transfers
	SweepInterval     time.Duration // find confirmed pay-ins whose split never ran
	ReminderInterval  time.Duration // check for upcoming expected-salary dates
	StaleAfter        time.Duration // age before a pay-in/payout is considered stuck
	BatchSize         int
	ReminderDaysAhead int
}

func DefaultConfig() Config {
	return Config{
		PayoutInterval:    1 * time.Minute,
		SweepInterval:     5 * time.Minute,
		ReminderInterval:  1 * time.Hour,
		StaleAfter:        2 * time.Minute,
		BatchSize:         50,
		ReminderDaysAhead: 3,
	}
}

// Worker runs PaySplit's reliability jobs:
//   - payout reconciliation (provider-truth for uncertain transfers)
//   - unsplit pay-in recovery (missed webhook / crash between credit and split)
//   - upcoming-salary reminders (email only, never a financial action)
type Worker struct {
	logger       *slog.Logger
	orchestrator *service.SplitOrchestrator
	cfg          Config
	wg           sync.WaitGroup
}

func New(logger *slog.Logger, orchestrator *service.SplitOrchestrator, cfg Config) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{logger: logger, orchestrator: orchestrator, cfg: cfg}
}

// Start launches each job loop. Every loop exits when ctx is cancelled.
func (w *Worker) Start(ctx context.Context) {
	w.run(ctx, "payout-reconciliation", w.cfg.PayoutInterval, func(ctx context.Context) {
		n, err := w.orchestrator.ReconcileStalePayouts(ctx, time.Now().Add(-w.cfg.StaleAfter), w.cfg.BatchSize)
		if err != nil {
			w.logger.Error("payout reconciliation failed", "err", err)
			return
		}
		if n > 0 {
			w.logger.Info("payouts reconciled", "count", n)
		}
	})

	w.run(ctx, "unsplit-payin-sweep", w.cfg.SweepInterval, func(ctx context.Context) {
		n, err := w.orchestrator.SweepUnsplitPayIns(ctx, time.Now().Add(-w.cfg.StaleAfter), w.cfg.BatchSize)
		if err != nil {
			w.logger.Error("unsplit pay-in sweep failed", "err", err)
			return
		}
		if n > 0 {
			w.logger.Info("recovered unsplit pay-ins", "count", n)
		}
	})

	w.run(ctx, "salary-reminders", w.cfg.ReminderInterval, func(ctx context.Context) {
		n, err := w.orchestrator.SendUpcomingSplitReminders(ctx, w.cfg.ReminderDaysAhead)
		if err != nil {
			w.logger.Error("salary reminders failed", "err", err)
			return
		}
		if n > 0 {
			w.logger.Info("salary reminders sent", "count", n)
		}
	})
}

// Wait blocks until every loop has exited. Call after cancelling the context.
func (w *Worker) Wait() {
	w.wg.Wait()
}

func (w *Worker) run(ctx context.Context, name string, interval time.Duration, job func(context.Context)) {
	if interval <= 0 {
		return
	}
	w.wg.Add(1)
	go func() {
		defer w.wg.Done()
		w.logger.Info("worker started", "job", name, "interval", interval.String())

		// Run once on startup so a restart quickly repairs stuck work, then on
		// the configured cadence.
		job(ctx)

		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				w.logger.Info("worker stopped", "job", name)
				return
			case <-ticker.C:
				job(ctx)
			}
		}
	}()
}
