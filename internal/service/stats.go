package service

import (
	"context"
	"database/sql"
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
	CategoryIncomeTotals(ctx context.Context, arg repository.CategoryIncomeTotalsParams) ([]repository.CategoryIncomeTotalsRow, error)
}

// MonthTotal is the income and expense of one month, both positive VND.
type MonthTotal struct {
	Month   time.Time // first day of the month
	Income  int64
	Expense int64
}

// CategoryTotal is the spending (ByCategory) or the income (IncomeByCategory)
// of one category in a month.
type CategoryTotal struct {
	CategoryID *int64 // nil = uncategorized
	Code       string // "" when uncategorized
	Name       string
	Group      string  // 50/30/20 group (GroupNeed, ...); "" when none. Spending only.
	Amount     int64   // positive VND
	Percent    float64 // share of the month's total, for display only (1 decimal)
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

// ByCategory returns the spending per category in the month that contains
// month, largest first, with each category's share of the total.
func (s *StatsService) ByCategory(ctx context.Context, month time.Time) ([]CategoryTotal, error) {
	from, to := MonthRange(month)
	rows, err := s.repo.CategoryExpenseTotals(ctx, repository.CategoryExpenseTotalsParams{FromDate: from, ToDate: to})
	if err != nil {
		return nil, fmt.Errorf("category totals %s: %w", from.Format("2006-01"), err)
	}
	out := make([]CategoryTotal, 0, len(rows))
	for _, r := range rows {
		row := categoryTotal(r.CategoryID, r.Code, r.Name, r.Expense)
		if r.BudgetGroup.Valid {
			row.Group = string(r.BudgetGroup.CategoriesBudgetGroup)
		}
		out = append(out, row)
	}
	return withPercents(out), nil
}

// IncomeByCategory returns the income per category in the month that
// contains month, largest first, with each category's share of the total.
func (s *StatsService) IncomeByCategory(ctx context.Context, month time.Time) ([]CategoryTotal, error) {
	from, to := MonthRange(month)
	rows, err := s.repo.CategoryIncomeTotals(ctx, repository.CategoryIncomeTotalsParams{FromDate: from, ToDate: to})
	if err != nil {
		return nil, fmt.Errorf("category income totals %s: %w", from.Format("2006-01"), err)
	}
	out := make([]CategoryTotal, 0, len(rows))
	for _, r := range rows {
		out = append(out, categoryTotal(r.CategoryID, r.Code, r.Name, r.Income))
	}
	return withPercents(out), nil
}

// categoryTotal builds one row of a by-category report. The two reports
// come from two sqlc row types with the same columns, so they share this.
func categoryTotal(id sql.NullInt64, code, name sql.NullString, amount int64) CategoryTotal {
	display := name.String
	if !id.Valid {
		display = "Chưa phân loại"
	}
	return CategoryTotal{CategoryID: ptrInt64(id), Code: code.String, Name: display, Amount: amount}
}

// withPercents fills each row's share of the sum of all rows.
func withPercents(rows []CategoryTotal) []CategoryTotal {
	var total int64
	for _, r := range rows {
		total += r.Amount
	}
	for i := range rows {
		rows[i].Percent = Percent(rows[i].Amount, total)
	}
	return rows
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
