package service

import (
	"context"
	"fmt"
	"time"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// maxStatsMonths bounds one monthly stats request.
const maxStatsMonths = 36

// StatsRepo is what StatsService needs. *repository.Queries satisfies it.
type StatsRepo interface {
	MonthlyTotals(ctx context.Context, arg repository.MonthlyTotalsParams) ([]repository.MonthlyTotalsRow, error)
	CategoryExpenseTotals(ctx context.Context, arg repository.CategoryExpenseTotalsParams) ([]repository.CategoryExpenseTotalsRow, error)
}

// MonthTotal is the income and expense of one month, both positive VND.
type MonthTotal struct {
	Month   time.Time // first day of the month
	Income  int64
	Expense int64
}

// CategoryTotal is the expense of one category in a month.
type CategoryTotal struct {
	CategoryID *int64 // nil = uncategorized
	Code       string // "" when uncategorized
	Name       string
	Expense    int64   // positive VND
	Percent    float64 // share of the month's expense, for display only (1 decimal)
}

// StatsService computes reports. The sums are done by MySQL (GROUP BY);
// money stays int64 all the way.
type StatsService struct {
	repo StatsRepo
}

// NewStatsService returns a StatsService backed by repo.
func NewStatsService(repo StatsRepo) *StatsService {
	return &StatsService{repo: repo}
}

// Monthly returns income and expense for each month from `from` to `to`,
// both included. Months without transactions are left out, so a range
// without data gives an empty, non-nil slice.
func (s *StatsService) Monthly(ctx context.Context, from, to time.Time) ([]MonthTotal, error) {
	start, _ := MonthRange(from)
	_, end := MonthRange(to)
	if !start.Before(end) {
		return nil, fmt.Errorf("%w: from must not be after to", ErrInvalidInput)
	}
	if start.AddDate(0, maxStatsMonths, 0).Before(end) {
		return nil, fmt.Errorf("%w: at most %d months per request", ErrInvalidInput, maxStatsMonths)
	}

	rows, err := s.repo.MonthlyTotals(ctx, repository.MonthlyTotalsParams{FromDate: start, ToDate: end})
	if err != nil {
		return nil, fmt.Errorf("monthly totals: %w", err)
	}
	out := make([]MonthTotal, 0, len(rows))
	for _, r := range rows {
		out = append(out, MonthTotal{
			Month:   time.Date(int(r.Year), time.Month(r.Month), 1, 0, 0, 0, 0, time.UTC),
			Income:  r.Income,
			Expense: r.Expense,
		})
	}
	return out, nil
}

// ByCategory returns the expense per category in the month that contains
// month, largest first, with each category's share of the total.
func (s *StatsService) ByCategory(ctx context.Context, month time.Time) ([]CategoryTotal, error) {
	from, to := MonthRange(month)
	rows, err := s.repo.CategoryExpenseTotals(ctx, repository.CategoryExpenseTotalsParams{FromDate: from, ToDate: to})
	if err != nil {
		return nil, fmt.Errorf("category totals %s: %w", from.Format("2006-01"), err)
	}

	var total int64
	for _, r := range rows {
		total += r.Expense
	}

	out := make([]CategoryTotal, 0, len(rows))
	for _, r := range rows {
		name := r.Name.String
		if !r.CategoryID.Valid {
			name = "Chưa phân loại"
		}
		out = append(out, CategoryTotal{
			CategoryID: ptrInt64(r.CategoryID),
			Code:       r.Code.String,
			Name:       name,
			Expense:    r.Expense,
			Percent:    Percent(r.Expense, total),
		})
	}
	return out, nil
}

// Percent returns part/total in percent, rounded to one decimal. The
// rounding is done on integers (tenths of a percent); the float is only the
// final display value, never used for money.
func Percent(part, total int64) float64 {
	if total <= 0 {
		return 0
	}
	tenths := (part*1000 + total/2) / total
	return float64(tenths) / 10
}
