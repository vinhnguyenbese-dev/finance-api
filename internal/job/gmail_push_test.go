package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// blockingSyncer records Sync calls. Each call sends on started, then waits
// for release (a closed release lets every call through) or ctx.
type blockingSyncer struct {
	mu      sync.Mutex
	calls   int
	errs    []error // returned by call i, nil past the end
	started chan struct{}
	release chan struct{}
}

func newBlockingSyncer() *blockingSyncer {
	return &blockingSyncer{started: make(chan struct{}, 10), release: make(chan struct{})}
}

func (s *blockingSyncer) Sync(ctx context.Context) (service.ImportResult, error) {
	s.mu.Lock()
	i := s.calls
	s.calls++
	s.mu.Unlock()
	s.started <- struct{}{}
	select {
	case <-s.release:
	case <-ctx.Done():
		return service.ImportResult{}, ctx.Err()
	}
	if i < len(s.errs) {
		return service.ImportResult{}, s.errs[i]
	}
	return service.ImportResult{}, nil
}

func (s *blockingSyncer) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

// waitStarted fails the test when no Sync starts within a second.
func waitStarted(t *testing.T, s *blockingSyncer) {
	t.Helper()
	select {
	case <-s.started:
	case <-time.After(time.Second):
		t.Fatal("Sync did not start")
	}
}

// runWorker starts w.Run and returns a func that stops it and waits.
func runWorker(w *GmailPushWorker) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	return func() { cancel(); <-done }
}

func TestGmailPushWorkerCoalescesABurst(t *testing.T) {
	s := newBlockingSyncer()
	w := NewGmailPushWorker(s)
	stop := runWorker(w)

	w.Notify()
	waitStarted(t, s) // the first Sync is running and holds the worker
	for range 4 {
		w.Notify() // must not block while the worker is busy
	}
	close(s.release)
	waitStarted(t, s) // the 4 signals became one more Sync
	stop()

	if got := s.count(); got != 2 {
		t.Errorf("Sync calls = %d, want 2", got)
	}
}

func TestGmailPushWorkerNotifyNeverBlocks(t *testing.T) {
	w := NewGmailPushWorker(newBlockingSyncer()) // Run never started
	done := make(chan struct{})
	go func() {
		for range 3 {
			w.Notify()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Notify blocked with nobody reading")
	}
}

func TestGmailPushWorkerKeepsRunningAfterAnError(t *testing.T) {
	s := newBlockingSyncer()
	s.errs = []error{errors.New("gmail unavailable")}
	close(s.release)
	w := NewGmailPushWorker(s)
	stop := runWorker(w)
	defer stop()

	w.Notify()
	waitStarted(t, s) // fails
	w.Notify()
	waitStarted(t, s) // the worker is still there for the next signal
}
