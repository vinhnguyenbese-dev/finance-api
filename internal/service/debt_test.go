package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// fakeDebtRepo keeps debts and payments in memory. txAmounts plays the
// transactions table and debtPortions the debt part that the
// transaction_lines view would give for each transaction.
type fakeDebtRepo struct {
	debts        []repository.Debt
	payments     []repository.CreateDebtPaymentParams
	txAmounts    map[int64]int64
	debtPortions map[int64]int64
	failWith     error
}

func (f *fakeDebtRepo) CreateDebt(_ context.Context, arg repository.CreateDebtParams) (sql.Result, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	id := int64(len(f.debts) + 1)
	f.debts = append(f.debts, repository.Debt{
		ID: id, Lender: arg.Lender, Principal: arg.Principal, BorrowedOn: arg.BorrowedOn,
		Note: arg.Note, TransactionID: arg.TransactionID,
	})
	return fakeResult{id: id}, nil
}

func (f *fakeDebtRepo) GetDebtForUpdate(_ context.Context, id int64) (repository.Debt, error) {
	for _, d := range f.debts {
		if d.ID == id {
			return d, nil
		}
	}
	return repository.Debt{}, sql.ErrNoRows
}

func (f *fakeDebtRepo) SumPaidForDebt(_ context.Context, debtID int64) (int64, error) {
	var paid int64
	for _, p := range f.payments {
		if p.DebtID == debtID {
			paid += p.Amount
		}
	}
	return paid, nil
}

func (f *fakeDebtRepo) GetTransactionAmountForUpdate(_ context.Context, id int64) (int64, error) {
	amount, ok := f.txAmounts[id]
	if !ok {
		return 0, sql.ErrNoRows
	}
	return amount, nil
}

func (f *fakeDebtRepo) DebtPortionOfTransaction(_ context.Context, transactionID int64) (int64, error) {
	return f.debtPortions[transactionID], nil
}

func (f *fakeDebtRepo) SumPaymentsForTransaction(_ context.Context, transactionID int64) (int64, error) {
	var used int64
	for _, p := range f.payments {
		if p.TransactionID == transactionID {
			used += p.Amount
		}
	}
	return used, nil
}

func (f *fakeDebtRepo) CreateDebtPayment(_ context.Context, arg repository.CreateDebtPaymentParams) error {
	if f.failWith != nil {
		return f.failWith
	}
	for _, p := range f.payments {
		if p.DebtID == arg.DebtID && p.TransactionID == arg.TransactionID {
			return &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
		}
	}
	f.payments = append(f.payments, arg)
	return nil
}

func (f *fakeDebtRepo) ListDebtBalances(context.Context) ([]repository.ListDebtBalancesRow, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	rows := make([]repository.ListDebtBalancesRow, 0, len(f.debts))
	for _, d := range f.debts {
		paid, _ := f.SumPaidForDebt(context.Background(), d.ID)
		rows = append(rows, repository.ListDebtBalancesRow{
			ID: d.ID, Lender: d.Lender, Principal: d.Principal, BorrowedOn: d.BorrowedOn,
			Note: d.Note, TransactionID: d.TransactionID, Paid: paid,
		})
	}
	return rows, nil
}

func newTestDebtService(repo *fakeDebtRepo) *DebtService {
	inTx := func(_ context.Context, fn func(DebtRepo) error) error { return fn(repo) }
	return NewDebtService(repo, inTx)
}

// debtsOfBa is the example from the design: Ba lent 300k (200k paid back)
// and later 500k (100k paid back). Transaction 1 (250k, 50k of it unused)
// and 2 are those repayments.
// Transaction 10 is a 300k transfer in the debt category, 11 the 500k Ba
// sent (income), 12 a food expense, 13 a 300k transfer whose debt part is
// 100k (the rest split off to another category).
func debtsOfBa() *fakeDebtRepo {
	return &fakeDebtRepo{
		debts: []repository.Debt{
			{ID: 1, Lender: "Ba", Principal: 300_000, BorrowedOn: date("2026-10-01")},
			{ID: 2, Lender: "Ba", Principal: 500_000, BorrowedOn: date("2026-11-01")},
		},
		payments: []repository.CreateDebtPaymentParams{
			{DebtID: 1, TransactionID: 1, Amount: 200_000},
			{DebtID: 2, TransactionID: 2, Amount: 100_000},
		},
		txAmounts:    map[int64]int64{1: -250_000, 2: -100_000, 10: -300_000, 11: 500_000, 12: -45_000, 13: -300_000},
		debtPortions: map[int64]int64{1: 250_000, 2: 100_000, 10: 300_000, 11: -500_000, 12: 0, 13: 100_000},
	}
}

func TestDebtServicePay(t *testing.T) {
	tests := []struct {
		name          string
		debtID, txID  int64
		amount        int64
		want          error
		wantRemaining int64 // of debtID afterwards, checked when want is nil
	}{
		{name: "pays off the first loan", debtID: 1, txID: 10, amount: 100_000, wantRemaining: 0},
		{name: "pays part of the second loan", debtID: 2, txID: 10, amount: 250_000, wantRemaining: 150_000},
		{name: "uses the debt part of a split transaction", debtID: 2, txID: 13, amount: 100_000, wantRemaining: 300_000},
		{name: "more than still owed", debtID: 1, txID: 10, amount: 100_001, want: ErrInvalidPayment},
		{name: "zero", debtID: 1, txID: 10, amount: 0, want: ErrInvalidPayment},
		{name: "negative", debtID: 1, txID: 10, amount: -1, want: ErrInvalidPayment},
		{name: "more than the transaction's debt part", debtID: 2, txID: 13, amount: 100_001, want: ErrNoDebtPart},
		{name: "income is not a repayment", debtID: 2, txID: 11, amount: 1_000, want: ErrNoDebtPart},
		{name: "expense in another category", debtID: 2, txID: 12, amount: 1_000, want: ErrNoDebtPart},
		{name: "transaction already pays this loan", debtID: 1, txID: 1, amount: 1_000, want: ErrPaymentExists},
		{name: "unknown loan", debtID: 99, txID: 10, amount: 1_000, want: ErrNotFound},
		{name: "unknown transaction", debtID: 1, txID: 99, amount: 1_000, want: ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := debtsOfBa()
			s := newTestDebtService(repo)
			err := s.Pay(context.Background(), tt.debtID, tt.txID, tt.amount)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Pay error = %v, want %v", err, tt.want)
			}
			if tt.want != nil {
				if len(repo.payments) != 2 {
					t.Errorf("payments = %d after a rejected payment, want 2", len(repo.payments))
				}
				return
			}
			d := findDebt(t, s, tt.debtID)
			if d.Remaining != tt.wantRemaining {
				t.Errorf("remaining = %d, want %d", d.Remaining, tt.wantRemaining)
			}
		})
	}
}

// One transfer can pay several loans, but only up to its debt part.
func TestDebtServicePaySplitsOneTransferAcrossLoans(t *testing.T) {
	repo := debtsOfBa()
	s := newTestDebtService(repo)
	ctx := context.Background()
	if err := s.Pay(ctx, 1, 10, 100_000); err != nil {
		t.Fatalf("first payment: %v", err)
	}
	if err := s.Pay(ctx, 2, 10, 200_000); err != nil {
		t.Fatalf("second payment: %v", err)
	}
	repo.debts = append(repo.debts, repository.Debt{ID: 3, Lender: "Mẹ", Principal: 500_000, BorrowedOn: date("2026-11-20")})
	if err := s.Pay(ctx, 3, 10, 1); !errors.Is(err, ErrNoDebtPart) {
		t.Fatalf("third payment error = %v, want ErrNoDebtPart: all 300k of the transfer is used", err)
	}
}

func TestDebtServiceBalances(t *testing.T) {
	repo := debtsOfBa()
	repo.debts = append(repo.debts,
		repository.Debt{ID: 3, Lender: "Mẹ", Principal: 500_000, BorrowedOn: date("2026-09-15")},
	)
	repo.payments = append(repo.payments, repository.CreateDebtPaymentParams{DebtID: 3, TransactionID: 10, Amount: 300_000})
	// The database orders by lender; the fake keeps insertion order, which
	// is the same here.
	got, err := newTestDebtService(repo).Balances(context.Background())
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("lenders = %d, want 2 (Ba, Mẹ)", len(got))
	}
	ba := got[0]
	if ba.Lender != "Ba" || ba.Remaining != 500_000 || len(ba.Debts) != 2 {
		t.Fatalf("Ba = %+v, want 500000 still owed over 2 loans", ba)
	}
	if ba.Debts[0].Paid != 200_000 || ba.Debts[0].Remaining != 100_000 {
		t.Errorf("Ba loan 1 = paid %d remaining %d, want 200000 and 100000", ba.Debts[0].Paid, ba.Debts[0].Remaining)
	}
	if ba.Debts[1].Paid != 100_000 || ba.Debts[1].Remaining != 400_000 {
		t.Errorf("Ba loan 2 = paid %d remaining %d, want 100000 and 400000", ba.Debts[1].Paid, ba.Debts[1].Remaining)
	}
	if me := got[1]; me.Lender != "Mẹ" || me.Remaining != 200_000 {
		t.Errorf("Mẹ = %+v, want 200000 still owed", me)
	}
}

// The same lender typed in another case is one person.
func TestDebtServiceBalancesGroupsLenderIgnoringCase(t *testing.T) {
	repo := &fakeDebtRepo{debts: []repository.Debt{
		{ID: 1, Lender: "Mẹ", Principal: 100_000, BorrowedOn: date("2026-10-01")},
		{ID: 2, Lender: "mẹ", Principal: 50_000, BorrowedOn: date("2026-11-01")},
	}}
	got, err := newTestDebtService(repo).Balances(context.Background())
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	if len(got) != 1 || got[0].Remaining != 150_000 || got[0].Lender != "Mẹ" {
		t.Fatalf("got %+v, want one lender Mẹ owing 150000", got)
	}
}

func TestDebtServiceCreateDebt(t *testing.T) {
	note := "học phí"
	long := strings.Repeat("a", MaxNoteLength+1)
	tests := []struct {
		name string
		in   CreateDebtInput
		want error
	}{
		{name: "valid", in: CreateDebtInput{Lender: " Mẹ ", Principal: 500_000, BorrowedOn: date("2026-12-01"), Note: &note}},
		{name: "no lender", in: CreateDebtInput{Lender: "  ", Principal: 500_000, BorrowedOn: date("2026-12-01")}, want: ErrInvalidDebt},
		{name: "lender too long", in: CreateDebtInput{Lender: strings.Repeat("a", maxLenderLength+1), Principal: 1, BorrowedOn: date("2026-12-01")}, want: ErrInvalidDebt},
		{name: "zero principal", in: CreateDebtInput{Lender: "Ba", Principal: 0, BorrowedOn: date("2026-12-01")}, want: ErrInvalidDebt},
		{name: "negative principal", in: CreateDebtInput{Lender: "Ba", Principal: -1, BorrowedOn: date("2026-12-01")}, want: ErrInvalidDebt},
		{name: "no date", in: CreateDebtInput{Lender: "Ba", Principal: 1}, want: ErrInvalidDebt},
		{name: "note too long", in: CreateDebtInput{Lender: "Ba", Principal: 1, BorrowedOn: date("2026-12-01"), Note: &long}, want: ErrInvalidNote},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeDebtRepo{}
			id, err := newTestDebtService(repo).CreateDebt(context.Background(), tt.in)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			if tt.want != nil {
				if len(repo.debts) != 0 {
					t.Errorf("stored %d debts after a rejected input", len(repo.debts))
				}
				return
			}
			if id != 1 || repo.debts[0].Lender != "Mẹ" || !repo.debts[0].Note.Valid {
				t.Errorf("stored %+v with id %d, want lender trimmed to Mẹ and the note kept", repo.debts[0], id)
			}
		})
	}
}

func findDebt(t *testing.T, s *DebtService, id int64) Debt {
	t.Helper()
	lenders, err := s.Balances(context.Background())
	if err != nil {
		t.Fatalf("Balances: %v", err)
	}
	for _, l := range lenders {
		for _, d := range l.Debts {
			if d.ID == id {
				return d
			}
		}
	}
	t.Fatalf("debt %d not listed", id)
	return Debt{}
}
