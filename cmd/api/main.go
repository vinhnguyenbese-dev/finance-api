package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql" // registers the "mysql" driver for database/sql
	"github.com/joho/godotenv"
	"github.com/vinhnguyenbese-dev/finance-api/internal/categorizer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/config"
	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
	"github.com/vinhnguyenbese-dev/finance-api/internal/job"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// shutdownTimeout is how long in-flight requests get to finish after Ctrl+C / SIGTERM.
const shutdownTimeout = 10 * time.Second

// General API info for swag: `swag init -g cmd/api/main.go -o docs` reads
// these lines and generates the docs package served at /swagger/index.html.
//
// @title        finance-api
// @version      1.0
// @description  Personal expense API: record transactions, import bank statements (CSV/XLSX), auto-categorize them and report monthly stats. Amounts are VND integers; negative means expense.
// @BasePath     /
//
// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
// @description                 Access token from POST /auth/login, sent as "Bearer <token>".
func main() {
	// JSON logs: one object per line, easy to search in Docker or a log service.
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))

	if err := run(); err != nil {
		slog.Error("api stopped with error", "err", err)
		os.Exit(1)
	}
	slog.Info("shutdown complete")
}

// run starts everything and blocks until a signal arrives, then shuts down
// in order: stop accepting requests and wait for in-flight ones, wait for
// the background job, close the database. Returning an error (instead of
// calling os.Exit deep inside) lets every defer run.
func run() error {
	// Local runs read .env; in Docker, Compose passes env directly and there is no file.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	db, err := openDB(cfg.DSN)
	if err != nil {
		return fmt.Errorf("open db: %w", err)
	}
	defer db.Close() // runs last: after the server and the job have stopped

	// ctx is cancelled on Ctrl+C / SIGTERM (docker compose stop sends SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Wiring: repository -> service -> handler -> router.
	queries := repository.New(db)
	txService := service.NewTransactionService(queries, inTx(db), categorizer.NewDefaultChain(queries))
	importService := service.NewImportService(txService)
	statsService := service.NewStatsService(queries)
	debtService := service.NewDebtService(queries, debtTx(db))
	investmentService := service.NewInvestmentService(queries, investmentTx(db))
	authService := service.NewAuthService(queries, service.AuthConfig{
		Secret: cfg.Auth.JWTSecret, AccessTTL: cfg.Auth.AccessTTL, RefreshTTL: cfg.Auth.RefreshTTL,
	})

	var wg sync.WaitGroup
	summaryJob := job.NewMonthlySummaryJob(service.NewSummaryService(summaryTx(db)), cfg.SummaryInterval)
	wg.Go(func() { summaryJob.Run(ctx) }) // stops when ctx is cancelled
	gmailPush := startGmail(ctx, &wg, cfg.Gmail, queries, importService)

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: newRouter(
			handler.NewHealthHandler(db),
			handler.NewTransactionHandler(txService),
			handler.NewImportHandler(importService),
			handler.NewStatsHandler(statsService),
			handler.NewWebHandler(txService, statsService, importService, debtService, investmentService),
			gmailPush, // nil when push is off: no /gmail/push route
			handler.NewAuthHandler(authService),
		),
		ReadHeaderTimeout: 5 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", srv.Addr)
		serveErr <- srv.ListenAndServe() // returns http.ErrServerClosed after Shutdown
	}()

	select {
	case err := <-serveErr:
		stop() // e.g. port already in use: stop the job too
		wg.Wait()
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		slog.Info("shutdown signal received, draining requests")
	}

	// A fresh context: ctx is already cancelled, but Shutdown needs time to drain.
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http shutdown: %w", err)
	}
	wg.Wait()
	return nil
}

// openDB creates the connection pool and checks the database once.
// An unreachable database is only logged: the API still starts and /health reports 503.
func openDB(dsn string) (*sql.DB, error) {
	// sql.Open only validates the DSN; it does not connect yet.
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(3 * time.Minute)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		slog.Warn("database not reachable at startup", "err", err)
	}

	return db, nil
}

// inTx adapts repository.InTx to service.TxFunc. It lives in main because
// only main knows both the concrete repository and the service.
func inTx(db *sql.DB) service.TxFunc {
	return func(ctx context.Context, fn func(service.TransactionRepo) error) error {
		return repository.InTx(ctx, db, func(q *repository.Queries) error { return fn(q) })
	}
}

// summaryTx adapts repository.InTx to service.SummaryTxFunc.
func summaryTx(db *sql.DB) service.SummaryTxFunc {
	return func(ctx context.Context, fn func(service.SummaryRepo) error) error {
		return repository.InTx(ctx, db, func(q *repository.Queries) error { return fn(q) })
	}
}

// debtTx adapts repository.InTx to service.DebtTxFunc.
func debtTx(db *sql.DB) service.DebtTxFunc {
	return func(ctx context.Context, fn func(service.DebtRepo) error) error {
		return repository.InTx(ctx, db, func(q *repository.Queries) error { return fn(q) })
	}
}

// investmentTx adapts repository.InTx to service.InvestmentTxFunc.
func investmentTx(db *sql.DB) service.InvestmentTxFunc {
	return func(ctx context.Context, fn func(service.InvestmentRepo) error) error {
		return repository.InTx(ctx, db, func(q *repository.Queries) error { return fn(q) })
	}
}
