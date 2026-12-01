package main

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/config"
	"github.com/vinhnguyenbese-dev/finance-api/internal/gmail"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
	"github.com/vinhnguyenbese-dev/finance-api/internal/job"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// gmailWatchEvery renews the Gmail watch. Gmail stops a watch after 7 days;
// Google advises renewing it once a day.
const gmailWatchEvery = 24 * time.Hour

// startGmail starts the Gmail sync job and, when push is configured, the
// watch renewal and the push worker, all stopping with ctx and counted in wg.
// It returns the push handler for the router, or nil when push is off.
// A Gmail client that cannot start (no token yet, unreadable credentials) is
// logged and the API runs without Gmail.
func startGmail(ctx context.Context, wg *sync.WaitGroup, cfg config.Gmail, store service.SyncStore, imp service.MailImporter) *handler.GmailPushHandler {
	if !cfg.Enabled() {
		return nil
	}
	client, err := gmail.New(ctx, cfg.CredentialsFile, cfg.TokenFile)
	if err != nil {
		slog.Error("gmail sync off: cannot start the Gmail client", "err", err)
		return nil
	}

	// One MailSyncService for the job and the push worker: its mutex keeps
	// their syncs from running at the same time.
	syncer := service.NewMailSyncService(client, store, imp, cfg.Sender, cfg.FirstQuery)
	syncJob := job.NewGmailSyncJob(syncer, cfg.SyncInterval)
	wg.Go(func() { syncJob.Run(ctx) })
	slog.Info("gmail sync on", "every", cfg.SyncInterval.String(), "push", cfg.PushEnabled())

	if !cfg.PushEnabled() {
		return nil
	}
	watchJob := job.NewGmailWatchJob(client, cfg.PubSubTopic, gmailWatchEvery)
	worker := job.NewGmailPushWorker(syncer)
	wg.Go(func() { watchJob.Run(ctx) })
	wg.Go(func() { worker.Run(ctx) })
	return handler.NewGmailPushHandler(gmail.IDTokenValidator{ServiceAccount: cfg.PushServiceAccount}, cfg.PushAudience, worker.Notify)
}
