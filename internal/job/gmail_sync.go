package job

import (
	"context"
	"log/slog"
	"time"
)

// GmailSyncJob reads new transfer receipts from Gmail on a schedule. It runs
// once at start, so mail that arrived while the app was off comes in at once;
// with push enabled it is the safety net and can run less often.
type GmailSyncJob struct {
	syncer   Syncer
	interval time.Duration
}

// NewGmailSyncJob returns a job that calls s.Sync every interval.
func NewGmailSyncJob(s Syncer, interval time.Duration) *GmailSyncJob {
	return &GmailSyncJob{syncer: s, interval: interval}
}

// RunOnce syncs once and logs what came in.
func (j *GmailSyncJob) RunOnce(ctx context.Context) error {
	res, err := j.syncer.Sync(ctx)
	if err != nil {
		return err
	}
	slog.InfoContext(ctx, "gmail sync done",
		"imported", res.Imported, "skipped", res.Skipped, "errors", len(res.Errors))
	return nil
}

// Run syncs at start and then every interval until ctx is cancelled. A failed
// sync is logged; the saved history id did not move, so the next run reads
// the same mail again.
func (j *GmailSyncJob) Run(ctx context.Context) {
	ticker := time.NewTicker(j.interval)
	defer ticker.Stop()
	slog.InfoContext(ctx, "gmail sync job started", "interval", j.interval.String())
	for {
		if err := j.RunOnce(ctx); err != nil && ctx.Err() == nil {
			slog.ErrorContext(ctx, "gmail sync failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
