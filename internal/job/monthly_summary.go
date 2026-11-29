// Package job runs background work that repeats on a timer.
package job

import (
	"context"
	"errors"
	"log/slog"
	"time"
)

// Summarizer rebuilds the summary of one month. *service.SummaryService satisfies it.
type Summarizer interface {
	Recompute(ctx context.Context, month time.Time) error
}

// MonthlySummaryJob keeps monthly_summaries up to date for the current and
// the previous month (late statements often land in the previous month).
type MonthlySummaryJob struct {
	summarizer Summarizer
	interval   time.Duration
	now        func() time.Time // replaced in tests
}

// NewMonthlySummaryJob returns a job that runs every interval.
func NewMonthlySummaryJob(s Summarizer, interval time.Duration) *MonthlySummaryJob {
	return &MonthlySummaryJob{summarizer: s, interval: interval, now: time.Now}
}

// RunOnce recomputes the previous and the current month. Tests call it
// directly instead of waiting for the ticker.
func (j *MonthlySummaryJob) RunOnce(ctx context.Context) error {
	now := j.now()
	thisMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	var errs []error
	for _, m := range []time.Time{thisMonth.AddDate(0, -1, 0), thisMonth} {
		if err := j.summarizer.Recompute(ctx, m); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Run runs the job once right away, then on every tick, until ctx is
// cancelled. It blocks: start it with `go` and cancel ctx to stop it.
func (j *MonthlySummaryJob) Run(ctx context.Context) {
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()

	slog.InfoContext(ctx, "monthly summary job started", "interval", j.interval.String())
	for {
		start := time.Now()
		if err := j.RunOnce(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "monthly summary job failed", "err", err)
		} else if err == nil {
			slog.InfoContext(ctx, "monthly summary job done", "took", time.Since(start).String())
		}

		// select waits for whichever happens first: shutdown or the next tick.
		select {
		case <-ctx.Done():
			slog.Info("monthly summary job stopped")
			return
		case <-ticker.C:
		}
	}
}
