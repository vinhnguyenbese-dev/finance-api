package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// fakeInvestmentRepo keeps funds and deposits in memory. txDates plays the
// transactions table and portions the invest part that the
// transaction_lines view would give for each transaction. calls records the
// order of the locking reads.
type fakeInvestmentRepo struct {
	funds       []repository.InvestmentFund
	deposits    []repository.CreateDepositParams
	txDates     map[int64]time.Time
	portions    map[int64]int64
	failWith    error
	depositable []repository.ListDepositableTransactionsRow
	listedLimit int32
	calls       []string
}

func (f *fakeInvestmentRepo) CreateFund(_ context.Context, arg repository.CreateFundParams) (sql.Result, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	for _, x := range f.funds {
		if strings.EqualFold(x.Name, arg.Name) {
			return nil, &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
		}
	}
	id := int64(len(f.funds) + 1)
	f.funds = append(f.funds, repository.InvestmentFund{ID: id, Name: arg.Name, Note: arg.Note})
	return fakeResult{id: id}, nil
}

func (f *fakeInvestmentRepo) GetFundForUpdate(_ context.Context, id int64) (repository.InvestmentFund, error) {
	f.calls = append(f.calls, "fund")
	for _, x := range f.funds {
		if x.ID == id {
			return x, nil
		}
	}
	return repository.InvestmentFund{}, sql.ErrNoRows
}

func (f *fakeInvestmentRepo) GetTransactionDateForUpdate(_ context.Context, id int64) (time.Time, error) {
	f.calls = append(f.calls, "transaction")
	d, ok := f.txDates[id]
	if !ok {
		return time.Time{}, sql.ErrNoRows
	}
	return d, nil
}

func (f *fakeInvestmentRepo) InvestPortionOfTransaction(_ context.Context, transactionID int64) (int64, error) {
	return f.portions[transactionID], nil
}

func (f *fakeInvestmentRepo) SumDepositsForTransaction(_ context.Context, transactionID sql.NullInt64) (int64, error) {
	var used int64
	for _, d := range f.deposits {
		if d.TransactionID.Valid && d.TransactionID == transactionID {
			used += d.Amount
		}
	}
	return used, nil
}

func (f *fakeInvestmentRepo) CreateDeposit(_ context.Context, arg repository.CreateDepositParams) error {
	if f.failWith != nil {
		return f.failWith
	}
	for _, d := range f.deposits {
		// Like MySQL's unique key: NULLs (deposits by hand) never clash.
		if d.FundID == arg.FundID && d.TransactionID.Valid && d.TransactionID == arg.TransactionID {
			return &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
		}
	}
	f.deposits = append(f.deposits, arg)
	return nil
}

func (f *fakeInvestmentRepo) ListFundTotals(context.Context) ([]repository.ListFundTotalsRow, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	rows := make([]repository.ListFundTotalsRow, 0, len(f.funds))
	for _, x := range f.funds {
		var sum int64
		for _, d := range f.deposits {
			if d.FundID == x.ID {
				sum += d.Amount
			}
		}
		rows = append(rows, repository.ListFundTotalsRow{ID: x.ID, Name: x.Name, Note: x.Note, Deposited: sum})
	}
	return rows, nil
}

func (f *fakeInvestmentRepo) ListDepositableTransactions(_ context.Context, limit int32) ([]repository.ListDepositableTransactionsRow, error) {
	f.listedLimit = limit
	return f.depositable, nil
}

func newTestInvestmentService(repo *fakeInvestmentRepo) *InvestmentService {
	inTx := func(_ context.Context, fn func(InvestmentRepo) error) error { return fn(repo) }
	return NewInvestmentService(repo, inTx)
}

// threeFunds: Hụi (1), Quỹ khẩn cấp (2), Quỹ mở VN30 (3). Transaction 10 is
// a 5,000,000 transfer in the invest category, 3,000,000 of it already in
// the emergency fund; 11 is money taken out of an investment (income, so
// its invest part is negative); 12 is a food expense.
func threeFunds() *fakeInvestmentRepo {
	return &fakeInvestmentRepo{
		funds: []repository.InvestmentFund{
			{ID: 1, Name: "Hụi"}, {ID: 2, Name: "Quỹ khẩn cấp"}, {ID: 3, Name: "Quỹ mở VN30"},
		},
		deposits: []repository.CreateDepositParams{
			{FundID: 2, TransactionID: txRef(10), Amount: 3_000_000, DepositedOn: date("2026-12-05")},
		},
		txDates:  map[int64]time.Time{10: date("2026-12-05"), 11: date("2026-12-06"), 12: date("2026-12-07")},
		portions: map[int64]int64{10: 5_000_000, 11: -1_000_000},
	}
}

func TestCreateFund(t *testing.T) {
	repo := &fakeInvestmentRepo{}
	svc := newTestInvestmentService(repo)

	id, err := svc.CreateFund(context.Background(), "  Hụi  ", nil)
	if err != nil || id != 1 {
		t.Fatalf("CreateFund = %d, %v; want 1, nil", id, err)
	}
	if got := repo.funds[0].Name; got != "Hụi" {
		t.Errorf("stored name = %q, want %q", got, "Hụi")
	}

	for _, name := range []string{"", "   ", strings.Repeat("a", 101)} {
		if _, err := svc.CreateFund(context.Background(), name, nil); !errors.Is(err, ErrInvalidFund) {
			t.Errorf("CreateFund(%q) error = %v, want ErrInvalidFund", name, err)
		}
	}
	if _, err := svc.CreateFund(context.Background(), strings.Repeat("ạ", 100), nil); err != nil {
		t.Errorf("CreateFund(100 characters) error = %v, want nil", err)
	}

	// Same name in another case: the unique key (collation _ci) refuses it.
	if _, err := svc.CreateFund(context.Background(), "hụi", nil); !errors.Is(err, ErrFundExists) {
		t.Errorf("CreateFund(duplicate) error = %v, want ErrFundExists", err)
	}

	long := strings.Repeat("x", 256)
	if _, err := svc.CreateFund(context.Background(), "Vàng", &long); !errors.Is(err, ErrInvalidNote) {
		t.Errorf("CreateFund(long note) error = %v, want ErrInvalidNote", err)
	}
}

func TestDepositManual(t *testing.T) {
	repo := threeFunds()
	svc := newTestInvestmentService(repo)
	ctx := context.Background()

	if err := svc.Deposit(ctx, DepositInput{FundID: 1, Amount: 2_000_000}); !errors.Is(err, ErrInvalidDeposit) {
		t.Errorf("undated manual deposit error = %v, want ErrInvalidDeposit", err)
	}
	if err := svc.Deposit(ctx, DepositInput{FundID: 1, Amount: 0, DepositedOn: date("2026-09-01")}); !errors.Is(err, ErrInvalidDeposit) {
		t.Errorf("zero deposit error = %v, want ErrInvalidDeposit", err)
	}
	if err := svc.Deposit(ctx, DepositInput{FundID: 9, Amount: 1, DepositedOn: date("2026-09-01")}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown fund error = %v, want ErrNotFound", err)
	}

	note := "đóng hụi tháng 9"
	if err := svc.Deposit(ctx, DepositInput{FundID: 1, Amount: 2_000_000, DepositedOn: date("2026-09-01"), Note: &note}); err != nil {
		t.Fatalf("manual deposit error = %v", err)
	}
	got := repo.deposits[len(repo.deposits)-1]
	if got.TransactionID.Valid || got.Amount != 2_000_000 || !got.DepositedOn.Equal(date("2026-09-01")) || got.Note.String != note {
		t.Errorf("stored deposit = %+v", got)
	}
}

func TestDepositFromTransaction(t *testing.T) {
	ctx := context.Background()
	tx := func(id int64) *int64 { return &id }

	t.Run("fits the unused part, dated by the transaction", func(t *testing.T) {
		repo := threeFunds()
		in := DepositInput{FundID: 3, TransactionID: tx(10), Amount: 2_000_000, DepositedOn: date("2026-01-01")}
		if err := newTestInvestmentService(repo).Deposit(ctx, in); err != nil {
			t.Fatalf("Deposit error = %v", err)
		}
		got := repo.deposits[len(repo.deposits)-1]
		if got.TransactionID != txRef(10) || !got.DepositedOn.Equal(date("2026-12-05")) {
			t.Errorf("stored deposit = %+v, want transaction 10 dated 2026-12-05", got)
		}
	})

	cases := []struct {
		name string
		in   DepositInput
		want error
	}{
		{"more than the unused part", DepositInput{FundID: 3, TransactionID: tx(10), Amount: 2_000_001}, ErrNoInvestPart},
		{"money taken out", DepositInput{FundID: 1, TransactionID: tx(11), Amount: 1}, ErrNoInvestPart},
		{"not an investment", DepositInput{FundID: 1, TransactionID: tx(12), Amount: 1}, ErrNoInvestPart},
		{"unknown transaction", DepositInput{FundID: 1, TransactionID: tx(99), Amount: 1}, ErrNotFound},
		{"unknown fund", DepositInput{FundID: 9, TransactionID: tx(10), Amount: 1}, ErrNotFound},
		{"same transaction, same fund", DepositInput{FundID: 2, TransactionID: tx(10), Amount: 1}, ErrDepositExists},
		{"negative amount", DepositInput{FundID: 1, TransactionID: tx(10), Amount: -5}, ErrInvalidDeposit},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := threeFunds()
			before := len(repo.deposits)
			if err := newTestInvestmentService(repo).Deposit(ctx, c.in); !errors.Is(err, c.want) {
				t.Errorf("Deposit error = %v, want %v", err, c.want)
			}
			if len(repo.deposits) != before {
				t.Errorf("a refused deposit was stored")
			}
		})
	}
}

func TestDepositLocksTransactionBeforeFund(t *testing.T) {
	repo := threeFunds()
	id := int64(10)
	if err := newTestInvestmentService(repo).Deposit(context.Background(), DepositInput{FundID: 1, TransactionID: &id, Amount: 1}); err != nil {
		t.Fatalf("Deposit error = %v", err)
	}
	if got := strings.Join(repo.calls, ","); got != "transaction,fund" {
		t.Errorf("lock order = %s, want transaction,fund", got)
	}
}

func TestFunds(t *testing.T) {
	repo := threeFunds()
	repo.deposits = append(repo.deposits, repository.CreateDepositParams{FundID: 1, Amount: 2_000_000, DepositedOn: date("2026-09-01")})
	funds, total, err := newTestInvestmentService(repo).Funds(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(funds) != 3 || funds[0].Name != "Hụi" || funds[0].Deposited != 2_000_000 ||
		funds[1].Deposited != 3_000_000 || funds[2].Deposited != 0 {
		t.Errorf("Funds = %+v", funds)
	}
	if total != 5_000_000 {
		t.Errorf("total = %d, want 5000000", total)
	}
}

func TestDepositableTransactions(t *testing.T) {
	repo := threeFunds()
	repo.depositable = []repository.ListDepositableTransactionsRow{
		{ID: 10, OccurredAt: date("2026-12-05"), Description: "invt quy", Unused: 2_000_000},
	}
	got, err := newTestInvestmentService(repo).DepositableTransactions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if repo.listedLimit != maxPayableTransactions {
		t.Errorf("limit = %d, want %d", repo.listedLimit, maxPayableTransactions)
	}
	if len(got) != 1 || got[0].ID != 10 || got[0].Amount != 2_000_000 || got[0].Counterparty != "" {
		t.Errorf("DepositableTransactions = %+v", got)
	}
}
