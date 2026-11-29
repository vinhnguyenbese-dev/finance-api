package service

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

type fakeStatsRepo struct {
	monthly    []repository.MonthlyTotalsRow
	categories []repository.CategoryExpenseTotalsRow
	gotMonthly repository.MonthlyTotalsParams
}

func (f *fakeStatsRepo) MonthlyTotals(_ context.Context, p repository.MonthlyTotalsParams) ([]repository.MonthlyTotalsRow, error) {
	f.gotMonthly = p
	return f.monthly, nil
}

func (f *fakeStatsRepo) CategoryExpenseTotals(context.Context, repository.CategoryExpenseTotalsParams) ([]repository.CategoryExpenseTotalsRow, error) {
	return f.categories, nil
}

func TestStatsMonthly(t *testing.T) {
	repo := &fakeStatsRepo{monthly: []repository.MonthlyTotalsRow{{Year: 2026, Month: 10, Income: 15000000, Expense: 1277000}}}
	svc := NewStatsService(repo)

	got, err := svc.Monthly(context.Background(), date("2026-01-01"), date("2026-11-01"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Month != date("2026-10-01") || got[0].Expense != 1277000 {
		t.Fatalf("got %+v", got)
	}
	// "to" is inclusive: the query must end on the first day of December.
	if repo.gotMonthly.FromDate != date("2026-01-01") || repo.gotMonthly.ToDate != date("2026-12-01") {
		t.Errorf("query range = %+v", repo.gotMonthly)
	}

	empty, err := NewStatsService(&fakeStatsRepo{}).Monthly(context.Background(), date("2030-01-01"), date("2030-02-01"))
	if err != nil || empty == nil || len(empty) != 0 {
		t.Errorf("no data = %#v, %v; want empty non-nil slice", empty, err)
	}
}

func TestStatsMonthlyInvalidRange(t *testing.T) {
	svc := NewStatsService(&fakeStatsRepo{})
	tests := []struct{ from, to string }{
		{"2026-11-01", "2026-10-01"}, // reversed
		{"2020-01-01", "2026-11-01"}, // too long
	}
	for _, tt := range tests {
		if _, err := svc.Monthly(context.Background(), date(tt.from), date(tt.to)); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s..%s err = %v, want ErrInvalidInput", tt.from, tt.to, err)
		}
	}
}

func TestStatsByCategory(t *testing.T) {
	repo := &fakeStatsRepo{categories: []repository.CategoryExpenseTotalsRow{
		{CategoryID: sql.NullInt64{Int64: 1, Valid: true}, Code: sql.NullString{String: "bill", Valid: true}, Name: sql.NullString{String: "Hoá đơn", Valid: true}, Expense: 2000},
		{Expense: 1000}, // uncategorized
	}}
	got, err := NewStatsService(repo).ByCategory(context.Background(), date("2026-11-15"))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Percent != 66.7 || got[1].Percent != 33.3 {
		t.Errorf("percents = %v, %v; want 66.7, 33.3", got[0].Percent, got[1].Percent)
	}
	if got[1].CategoryID != nil || got[1].Name != "Chưa phân loại" {
		t.Errorf("uncategorized row = %+v", got[1])
	}
}

func TestPercent(t *testing.T) {
	tests := []struct {
		part, total int64
		want        float64
	}{
		{1, 3, 33.3}, {2, 3, 66.7}, {1, 1, 100}, {0, 5, 0}, {5, 0, 0},
	}
	for _, tt := range tests {
		if got := percent(tt.part, tt.total); got != tt.want {
			t.Errorf("percent(%d, %d) = %v, want %v", tt.part, tt.total, got, tt.want)
		}
	}
}
