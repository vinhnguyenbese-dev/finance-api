package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeWatcher struct {
	mu     sync.Mutex
	topics []string
	err    error
}

func (f *fakeWatcher) Watch(_ context.Context, topic string) (uint64, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.topics = append(f.topics, topic)
	return 600, time.Now().Add(7 * 24 * time.Hour), f.err
}

func (f *fakeWatcher) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.topics)
}

// runWatchJob runs the job until the watcher was called n times, then stops it.
func runWatchJob(t *testing.T, w *fakeWatcher, n int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { NewGmailWatchJob(w, "projects/p/topics/t", 10*time.Millisecond).Run(ctx); close(done) }()
	deadline := time.After(2 * time.Second)
	for w.calls() < n {
		select {
		case <-deadline:
			cancel()
			t.Fatalf("Watch called %d times, want at least %d", w.calls(), n)
		case <-time.After(time.Millisecond):
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

func TestGmailWatchJobRenews(t *testing.T) {
	w := &fakeWatcher{}
	runWatchJob(t, w, 3) // once at start, then on every tick
	for _, topic := range w.topics {
		if topic != "projects/p/topics/t" {
			t.Errorf("topic = %q", topic)
		}
	}
}

func TestGmailWatchJobKeepsRunningAfterAnError(t *testing.T) {
	runWatchJob(t, &fakeWatcher{err: errors.New("pubsub 403")}, 2)
}

func TestGmailWatchJobWatchesAtStart(t *testing.T) {
	w := &fakeWatcher{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go NewGmailWatchJob(w, "projects/p/topics/t", time.Hour).Run(ctx)
	deadline := time.After(time.Second)
	for w.calls() == 0 {
		select {
		case <-deadline:
			t.Fatal("no Watch call at start; the first renewal must not wait a full interval")
		case <-time.After(time.Millisecond):
		}
	}
}
