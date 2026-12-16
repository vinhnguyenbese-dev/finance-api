package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// maxLenderLength is the longest lender name, in characters
// (column debts.lender is VARCHAR(100)).
const maxLenderLength = 100

// DebtRepo is the part of the repository DebtService needs.
type DebtRepo interface {
	CreateDebt(ctx context.Context, arg repository.CreateDebtParams) (sql.Result, error)
	GetDebtForUpdate(ctx context.Context, id int64) (repository.Debt, error)
	SumPaidForDebt(ctx context.Context, debtID int64) (int64, error)
	GetTransactionDateForUpdate(ctx context.Context, id int64) (time.Time, error)
	DebtPortionOfTransaction(ctx context.Context, transactionID int64) (int64, error)
	SumPaymentsForTransaction(ctx context.Context, transactionID sql.NullInt64) (int64, error)
	CreateDebtPayment(ctx context.Context, arg repository.CreateDebtPaymentParams) error
	ListDebtBalances(ctx context.Context) ([]repository.ListDebtBalancesRow, error)
	ListPayableTransactions(ctx context.Context, limit int32) ([]repository.ListPayableTransactionsRow, error)
	ListBorrowTransactions(ctx context.Context, limit int32) ([]repository.ListBorrowTransactionsRow, error)
}

// DebtTxFunc runs fn inside one database transaction.
type DebtTxFunc func(ctx context.Context, fn func(DebtRepo) error) error

// DebtService records money the user borrowed and the transfers that pay it back.
type DebtService struct {
	repo DebtRepo
	inTx DebtTxFunc
}

// NewDebtService returns a DebtService backed by repo. inTx runs Pay atomically.
func NewDebtService(repo DebtRepo, inTx DebtTxFunc) *DebtService {
	return &DebtService{repo: repo, inTx: inTx}
}

// CreateDebtInput is one loan: who lent how much, and when.
type CreateDebtInput struct {
	Lender        string
	Principal     int64
	BorrowedOn    time.Time // ignored with TransactionID: the transfer's date is used
	Note          *string   // optional
	TransactionID *int64    // optional; the transfer the money came in with
}

// Debt is one loan with what has been paid back so far.
type Debt struct {
	ID            int64
	Lender        string
	Principal     int64
	BorrowedOn    time.Time
	Note          *string
	TransactionID *int64
	Paid          int64
	Remaining     int64
}

// LenderDebts groups the loans from one lender.
type LenderDebts struct {
	Lender    string
	Remaining int64 // still owed over all the lender's loans
	Debts     []Debt
}

// CreateDebt validates in, stores it and returns the new debt's id. A loan
// tied to a transaction is dated by it.
func (s *DebtService) CreateDebt(ctx context.Context, in CreateDebtInput) (int64, error) {
	lender := strings.TrimSpace(in.Lender)
	if lender == "" || utf8.RuneCountInString(lender) > maxLenderLength ||
		in.Principal <= 0 || (in.BorrowedOn.IsZero() && in.TransactionID == nil) {
		return 0, ErrInvalidDebt
	}
	if in.TransactionID != nil {
		day, err := s.repo.GetTransactionDateForUpdate(ctx, *in.TransactionID)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, ErrNotFound
		}
		if err != nil {
			return 0, fmt.Errorf("get transaction %d: %w", *in.TransactionID, err)
		}
		in.BorrowedOn = day
	}
	arg := repository.CreateDebtParams{Lender: lender, Principal: in.Principal, BorrowedOn: in.BorrowedOn}
	if in.Note != nil {
		note, err := cleanNote(*in.Note)
		if err != nil {
			return 0, err
		}
		arg.Note = sql.NullString{String: note, Valid: note != ""}
	}
	if in.TransactionID != nil {
		arg.TransactionID = sql.NullInt64{Int64: *in.TransactionID, Valid: true}
	}
	res, err := s.repo.CreateDebt(ctx, arg)
	if err != nil {
		return 0, fmt.Errorf("create debt: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create debt: %w", err)
	}
	return id, nil
}

// PayInput is one repayment of a loan. With TransactionID it is part of
// that transaction, dated by it; without, it was paid by hand (cash, or from
// an account not in the book) on PaidOn.
type PayInput struct {
	DebtID        int64
	TransactionID *int64    // nil: paid by hand
	Amount        int64     // positive VND
	PaidOn        time.Time // used only when paid by hand
	Note          *string   // optional, e.g. "tiền mặt"
}

// Pay records a repayment. The amount must fit what is still owed on the
// loan and, when it goes through a transaction, the part of that
// transaction in the debt category that no other payment uses yet.
func (s *DebtService) Pay(ctx context.Context, in PayInput) error {
	if in.Amount <= 0 {
		return ErrInvalidPayment
	}
	arg := repository.CreateDebtPaymentParams{DebtID: in.DebtID, Amount: in.Amount, PaidOn: in.PaidOn}
	if in.TransactionID == nil && in.PaidOn.IsZero() {
		return ErrInvalidDate
	}
	if in.Note != nil {
		note, err := cleanNote(*in.Note)
		if err != nil {
			return err
		}
		arg.Note = sql.NullString{String: note, Valid: note != ""}
	}
	return s.inTx(ctx, func(r DebtRepo) error {
		// Lock the transaction first, then the debt: every Pay takes the
		// locks in the same order, so two payments cannot deadlock.
		if in.TransactionID != nil {
			paidOn, err := r.GetTransactionDateForUpdate(ctx, *in.TransactionID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrNotFound
				}
				return fmt.Errorf("lock transaction %d: %w", *in.TransactionID, err)
			}
			arg.TransactionID = sql.NullInt64{Int64: *in.TransactionID, Valid: true}
			arg.PaidOn = paidOn
		}
		debt, err := r.GetDebtForUpdate(ctx, in.DebtID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock debt %d: %w", in.DebtID, err)
		}

		paid, err := r.SumPaidForDebt(ctx, in.DebtID)
		if err != nil {
			return fmt.Errorf("sum paid for debt %d: %w", in.DebtID, err)
		}
		if in.Amount > debt.Principal-paid {
			return ErrInvalidPayment
		}

		if in.TransactionID != nil {
			portion, err := r.DebtPortionOfTransaction(ctx, *in.TransactionID)
			if err != nil {
				return fmt.Errorf("debt part of transaction %d: %w", *in.TransactionID, err)
			}
			used, err := r.SumPaymentsForTransaction(ctx, arg.TransactionID)
			if err != nil {
				return fmt.Errorf("payments of transaction %d: %w", *in.TransactionID, err)
			}
			if in.Amount > portion-used {
				return ErrNoDebtPart
			}
		}

		err = r.CreateDebtPayment(ctx, arg)
		if repository.IsDuplicateKey(err) {
			return ErrPaymentExists
		}
		if err != nil {
			return fmt.Errorf("create debt payment: %w", err)
		}
		return nil
	})
}

// Balances lists every loan grouped by lender, ignoring case in the name.
// The rows come ordered by lender, so one pass is enough.
func (s *DebtService) Balances(ctx context.Context) ([]LenderDebts, error) {
	rows, err := s.repo.ListDebtBalances(ctx)
	if err != nil {
		return nil, fmt.Errorf("list debt balances: %w", err)
	}
	var out []LenderDebts
	for _, row := range rows {
		d := Debt{
			ID: row.ID, Lender: row.Lender, Principal: row.Principal, BorrowedOn: row.BorrowedOn,
			Paid: row.Paid, Remaining: row.Principal - row.Paid,
		}
		if row.Note.Valid {
			d.Note = &row.Note.String
		}
		if row.TransactionID.Valid {
			d.TransactionID = &row.TransactionID.Int64
		}
		if n := len(out); n > 0 && strings.EqualFold(out[n-1].Lender, d.Lender) {
			out[n-1].Debts = append(out[n-1].Debts, d)
			out[n-1].Remaining += d.Remaining
			continue
		}
		out = append(out, LenderDebts{Lender: d.Lender, Remaining: d.Remaining, Debts: []Debt{d}})
	}
	return out, nil
}

// maxPayableTransactions caps the transactions the payment form offers: the
// newest ones are the ones a payment is recorded for.
const maxPayableTransactions = 50

// TransactionChoice is a transaction a form can pick: a transfer that can
// still pay back a loan or go to an investment fund, or money received as a
// loan.
type TransactionChoice struct {
	ID           int64
	OccurredAt   time.Time
	Description  string
	Counterparty string // "" when the bank gave none
	Amount       int64  // positive VND: still free to use, or received as a loan
}

// PayableTransactions lists the newest transactions that can still pay back
// a loan, with how much of each is free.
func (s *DebtService) PayableTransactions(ctx context.Context) ([]TransactionChoice, error) {
	rows, err := s.repo.ListPayableTransactions(ctx, maxPayableTransactions)
	if err != nil {
		return nil, fmt.Errorf("list payable transactions: %w", err)
	}
	out := make([]TransactionChoice, 0, len(rows))
	for _, r := range rows {
		out = append(out, TransactionChoice{
			ID: r.ID, OccurredAt: r.OccurredAt, Description: r.Description,
			Counterparty: r.Counterparty.String, Amount: r.Unused,
		})
	}
	return out, nil
}

// BorrowTransactions lists the newest money received in the debt category
// that no loan is tied to yet: what a new loan can be recorded from.
func (s *DebtService) BorrowTransactions(ctx context.Context) ([]TransactionChoice, error) {
	rows, err := s.repo.ListBorrowTransactions(ctx, maxPayableTransactions)
	if err != nil {
		return nil, fmt.Errorf("list borrow transactions: %w", err)
	}
	out := make([]TransactionChoice, 0, len(rows))
	for _, r := range rows {
		out = append(out, TransactionChoice{
			ID: r.ID, OccurredAt: r.OccurredAt, Description: r.Description,
			Counterparty: r.Counterparty.String, Amount: r.Received,
		})
	}
	return out, nil
}
