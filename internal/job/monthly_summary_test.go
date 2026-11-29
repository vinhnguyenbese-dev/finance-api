package job

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeSummarizer struct {
	mu     sync.Mutex
	months []time.Time
	err    error
}

func (f *fakeSummarizer) Recompute(_ context.Context, month time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.months = append(f.months, month)
	return f.err
}

func (f *fakeSummarizer) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.months)
}

func TestRunOnceRecomputesPreviousAndCurrentMonth(t *testing.T) {
	tests := []struct {
		now        time.Time
		prev, curr string
	}{
		{time.Date(2026, 11, 21, 15, 0, 0, 0, time.UTC), "2026-10", "2026-11"},
		{time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC), "2026-12", "2027-01"}, // across a year
	}
	for _, tt := range tests {
		f := &fakeSummarizer{}
		j := NewMonthlySummaryJob(f, time.Hour)
		j.now = func() time.Time { return tt.now }

		if err := j.RunOnce(context.Background()); err != nil {
			t.Fatal(err)
		}
		if len(f.months) != 2 || f.months[0].Format("2006-01") != tt.prev || f.months[1].Format("2006-01") != tt.curr {
			t.Errorf("now %v: months = %v, want %s, %s", tt.now, f.months, tt.prev, tt.curr)
		}
	}
}

func TestRunOnceReportsErrors(t *testing.T) {
	boom := errors.New("db down")
	j := NewMonthlySummaryJob(&fakeSummarizer{err: boom}, time.Hour)
	if err := j.RunOnce(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

func TestRunStopsWhenContextIsCancelled(t *testing.T) {
	f := &fakeSummarizer{}
	j := NewMonthlySummaryJob(f, 10*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())

	done := make(chan struct{})
	go func() {
		j.Run(ctx)
		close(done)
	}()

	time.Sleep(35 * time.Millisecond) // first run + a few ticks
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not return after cancel: goroutine leak")
	}
	if f.calls() < 4 { // 2 months per run, at least 2 runs
		t.Errorf("Recompute called %d times, want at least 4", f.calls())
	}
}
