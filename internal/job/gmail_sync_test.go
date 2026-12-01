package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// countingSyncer counts Sync calls and returns err every time.
type countingSyncer struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (s *countingSyncer) Sync(context.Context) (service.ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls++
	return service.ImportResult{Imported: 1, Errors: []service.RowError{}}, s.err
}

func (s *countingSyncer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// waitCalls fails the test when s was not called n times within a second.
func waitCalls(t *testing.T, s *countingSyncer, n int) {
	t.Helper()
	deadline := time.After(time.Second)
	for s.count() < n {
		select {
		case <-deadline:
			t.Fatalf("Sync called %d times, want at least %d", s.count(), n)
		case <-time.After(time.Millisecond):
		}
	}
}

func TestGmailSyncJobSyncsAtStartThenOnSchedule(t *testing.T) {
	s := &countingSyncer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { NewGmailSyncJob(s, 10*time.Millisecond).Run(ctx); close(done) }()

	waitCalls(t, s, 3)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop after cancel")
	}
}

func TestGmailSyncJobCatchesUpAtStart(t *testing.T) {
	s := &countingSyncer{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go NewGmailSyncJob(s, time.Hour).Run(ctx)
	waitCalls(t, s, 1) // mail that came while the app was off, without waiting an hour
}

func TestGmailSyncJobKeepsRunningAfterAnError(t *testing.T) {
	s := &countingSyncer{err: errors.New("gmail unavailable")}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go NewGmailSyncJob(s, 10*time.Millisecond).Run(ctx)
	waitCalls(t, s, 2)
}

func TestGmailSyncJobRunOnce(t *testing.T) {
	want := errors.New("gmail unavailable")
	if err := NewGmailSyncJob(&countingSyncer{err: want}, time.Hour).RunOnce(context.Background()); !errors.Is(err, want) {
		t.Errorf("RunOnce err = %v, want %v", err, want)
	}
}
