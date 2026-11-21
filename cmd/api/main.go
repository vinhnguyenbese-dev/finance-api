package main

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"os/signal"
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

func main() {
	// Local runs read .env; in Docker, Compose passes env directly and there is no file.
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalf("load .env: %v", err)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	db, err := openDB(cfg.DSN)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}
	defer db.Close()

	// ctx is cancelled on Ctrl+C / SIGTERM; background jobs stop with it.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Wiring: repository -> service -> handler -> router.
	queries := repository.New(db)
	txService := service.NewTransactionService(queries, inTx(db), newCategorizer(cfg, queries))

	summaryJob := job.NewMonthlySummaryJob(service.NewSummaryService(summaryTx(db)), cfg.SummaryInterval)
	go summaryJob.Run(ctx)

	r := newRouter(
		handler.NewHealthHandler(db),
		handler.NewTransactionHandler(txService),
		handler.NewImportHandler(service.NewImportService(txService)),
		handler.NewStatsHandler(service.NewStatsService(queries)),
	)

	if err := r.Run(":" + cfg.Port); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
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
		log.Printf("warning: database not reachable at startup: %v", err)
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

// newCategorizer builds the chain, cheapest first: learned rules (they win
// over default keywords), keywords, then the AI when OLLAMA_URL is set.
func newCategorizer(cfg config.Config, queries *repository.Queries) categorizer.Categorizer {
	chain := categorizer.Chain{
		categorizer.NewRuleCategorizer(queries),
		categorizer.NewKeywordCategorizer(categorizer.DefaultKeywords),
	}
	if cfg.OllamaURL != "" {
		chain = append(chain, categorizer.NewOllamaCategorizer(categorizer.OllamaConfig{
			BaseURL:       cfg.OllamaURL,
			Model:         cfg.OllamaModel,
			Timeout:       cfg.OllamaTimeout,
			MinConfidence: cfg.AIMinConfidence,
		}, categorizer.DefaultOptions))
	}
	return chain
}
