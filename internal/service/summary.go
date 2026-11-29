package service

import (
	"context"
	"fmt"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// SummaryRepo is what SummaryService needs. *repository.Queries satisfies it.
type SummaryRepo interface {
	DeleteMonthlySummaries(ctx context.Context, month time.Time) error
	InsertMonthlySummaries(ctx context.Context, arg repository.InsertMonthlySummariesParams) error
}

// SummaryTxFunc runs fn inside one database transaction.
type SummaryTxFunc func(ctx context.Context, fn func(SummaryRepo) error) error

// SummaryService rebuilds the monthly_summaries table.
type SummaryService struct {
	inTx SummaryTxFunc
}

// NewSummaryService returns a SummaryService writing through inTx.
func NewSummaryService(inTx SummaryTxFunc) *SummaryService {
	return &SummaryService{inTx: inTx}
}

// Recompute rebuilds the summary rows of the month that contains month.
// It deletes the month's rows and inserts fresh totals in one transaction,
// so running it twice gives the same numbers (never doubled), and a
// category that no longer has transactions does not keep a stale row.
func (s *SummaryService) Recompute(ctx context.Context, month time.Time) error {
	from, to := MonthRange(month)
	err := s.inTx(ctx, func(repo SummaryRepo) error {
		if err := repo.DeleteMonthlySummaries(ctx, from); err != nil {
			return fmt.Errorf("delete old summaries: %w", err)
		}
		if err := repo.InsertMonthlySummaries(ctx, repository.InsertMonthlySummariesParams{Month: from, NextMonth: to}); err != nil {
			return fmt.Errorf("insert summaries: %w", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("recompute %s: %w", from.Format("2006-01"), err)
	}
	return nil
}
