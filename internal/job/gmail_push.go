package job

import (
	"context"
	"log/slog"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// Syncer reads new receipts from the mailbox. *service.MailSyncService
// satisfies it.
type Syncer interface {
	Sync(ctx context.Context) (service.ImportResult, error)
}

// GmailPushWorker turns Gmail push notifications into syncs. Notifications
// come in bursts, twice, or out of order, and Sync always starts from the
// saved history id, so a burst needs only one more Sync: signals collapse into
// a channel of capacity 1, and one goroutine (Run) makes every Sync call.
type GmailPushWorker struct {
	syncer Syncer
	signal chan struct{}
}

// NewGmailPushWorker returns a worker that syncs through s.
func NewGmailPushWorker(s Syncer) *GmailPushWorker {
	return &GmailPushWorker{syncer: s, signal: make(chan struct{}, 1)}
}

// Notify asks for a sync and returns at once. When a sync is already waiting
// to run, the signal is dropped: that sync will see the new mail too.
func (w *GmailPushWorker) Notify() {
	select {
	case w.signal <- struct{}{}:
	default:
	}
}

// Run syncs once per pending signal until ctx is cancelled. A failed sync is
// logged and left for the next signal or the scheduled sync to retry.
func (w *GmailPushWorker) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-w.signal:
		}
		res, err := w.syncer.Sync(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "gmail push sync failed", "err", err)
			}
			continue
		}
		slog.InfoContext(ctx, "gmail push sync done",
			"imported", res.Imported, "skipped", res.Skipped, "errors", len(res.Errors))
	}
}
