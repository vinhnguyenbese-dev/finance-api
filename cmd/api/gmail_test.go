package main

import (
	"context"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/config"
)

// Gmail not configured, or a client that cannot start, leaves the API running
// without the sync and without the push route.
func TestStartGmailOff(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.json")
	tests := []struct {
		name string
		cfg  config.Gmail
	}{
		{name: "not configured", cfg: config.Gmail{}},
		{name: "files missing", cfg: config.Gmail{
			CredentialsFile: missing, TokenFile: missing, Sender: "bank@example.com", SyncInterval: time.Minute,
			PubSubTopic: "projects/p/topics/t", PushAudience: "aud", PushServiceAccount: "push@example.com",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var wg sync.WaitGroup
			if h := startGmail(context.Background(), &wg, tt.cfg, nil, nil); h != nil {
				t.Error("got a push handler, want nil")
			}
			wg.Wait()
		})
	}
}
