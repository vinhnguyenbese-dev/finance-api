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
	GetTransactionAmountForUpdate(ctx context.Context, id int64) (int64, error)
	DebtPortionOfTransaction(ctx context.Context, transactionID int64) (int64, error)
	SumPaymentsForTransaction(ctx context.Context, transactionID int64) (int64, error)
	CreateDebtPayment(ctx context.Context, arg repository.CreateDebtPaymentParams) error
	ListDebtBalances(ctx context.Context) ([]repository.ListDebtBalancesRow, error)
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
	BorrowedOn    time.Time
	Note          *string // optional
	TransactionID *int64  // optional; the transfer the money came in with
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

// CreateDebt validates in, stores it and returns the new debt's id.
func (s *DebtService) CreateDebt(ctx context.Context, in CreateDebtInput) (int64, error) {
	lender := strings.TrimSpace(in.Lender)
	if lender == "" || utf8.RuneCountInString(lender) > maxLenderLength ||
		in.Principal <= 0 || in.BorrowedOn.IsZero() {
		return 0, ErrInvalidDebt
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

// Pay records that amount of transaction transactionID paid back debt debtID.
// The amount must fit both what is still owed on the debt and the part of
// the transaction in the debt category that no other payment uses yet.
func (s *DebtService) Pay(ctx context.Context, debtID, transactionID, amount int64) error {
	if amount <= 0 {
		return ErrInvalidPayment
	}
	return s.inTx(ctx, func(r DebtRepo) error {
		// Lock the transaction first, then the debt: every Pay takes the
		// locks in the same order, so two payments cannot deadlock.
		if _, err := r.GetTransactionAmountForUpdate(ctx, transactionID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock transaction %d: %w", transactionID, err)
		}
		debt, err := r.GetDebtForUpdate(ctx, debtID)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock debt %d: %w", debtID, err)
		}

		paid, err := r.SumPaidForDebt(ctx, debtID)
		if err != nil {
			return fmt.Errorf("sum paid for debt %d: %w", debtID, err)
		}
		if amount > debt.Principal-paid {
			return ErrInvalidPayment
		}

		portion, err := r.DebtPortionOfTransaction(ctx, transactionID)
		if err != nil {
			return fmt.Errorf("debt part of transaction %d: %w", transactionID, err)
		}
		used, err := r.SumPaymentsForTransaction(ctx, transactionID)
		if err != nil {
			return fmt.Errorf("payments of transaction %d: %w", transactionID, err)
		}
		if amount > portion-used {
			return ErrNoDebtPart
		}

		err = r.CreateDebtPayment(ctx, repository.CreateDebtPaymentParams{
			DebtID: debtID, TransactionID: transactionID, Amount: amount,
		})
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
