package job

import (
	"context"
	"log/slog"
	"time"
)

// Watcher asks Gmail to publish mailbox changes to a Pub/Sub topic.
// *gmail.Client satisfies it.
type Watcher interface {
	Watch(ctx context.Context, topic string) (historyID uint64, expiration time.Time, err error)
}

// GmailWatchJob keeps the Gmail watch alive. A watch expires after 7 days,
// so the job renews it at start and then every interval (a day).
type GmailWatchJob struct {
	watcher Watcher
	topic   string
	every   time.Duration
}

// NewGmailWatchJob returns a job that watches topic through w every interval.
func NewGmailWatchJob(w Watcher, topic string, every time.Duration) *GmailWatchJob {
	return &GmailWatchJob{watcher: w, topic: topic, every: every}
}

// Run renews the watch until ctx is cancelled. A failed renewal is logged
// and tried again at the next tick; the scheduled sync still reads mail
// meanwhile.
func (j *GmailWatchJob) Run(ctx context.Context) {
	ticker := time.NewTicker(j.every)
	defer ticker.Stop()
	for {
		if _, expires, err := j.watcher.Watch(ctx, j.topic); err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "gmail watch failed", "err", err)
			}
		} else {
			slog.InfoContext(ctx, "gmail watch renewed", "expires", expires)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
