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

// maxFundNameLength is the longest fund name, in characters
// (column investment_funds.name is VARCHAR(100)).
const maxFundNameLength = 100

// InvestmentRepo is the part of the repository InvestmentService needs.
type InvestmentRepo interface {
	CreateFund(ctx context.Context, arg repository.CreateFundParams) (sql.Result, error)
	GetFundForUpdate(ctx context.Context, id int64) (repository.InvestmentFund, error)
	GetTransactionDateForUpdate(ctx context.Context, id int64) (time.Time, error)
	InvestPortionOfTransaction(ctx context.Context, transactionID int64) (int64, error)
	SumDepositsForTransaction(ctx context.Context, transactionID sql.NullInt64) (int64, error)
	CreateDeposit(ctx context.Context, arg repository.CreateDepositParams) error
	ListFundTotals(ctx context.Context) ([]repository.ListFundTotalsRow, error)
	ListDepositableTransactions(ctx context.Context, limit int32) ([]repository.ListDepositableTransactionsRow, error)
}

// InvestmentTxFunc runs fn inside one database transaction.
type InvestmentTxFunc func(ctx context.Context, fn func(InvestmentRepo) error) error

// InvestmentService records where invested money went: the funds (hụi, an
// emergency fund, an index fund, ...) and each deposit into them.
type InvestmentService struct {
	repo InvestmentRepo
	inTx InvestmentTxFunc
}

// NewInvestmentService returns an InvestmentService backed by repo. inTx
// runs Deposit atomically.
func NewInvestmentService(repo InvestmentRepo, inTx InvestmentTxFunc) *InvestmentService {
	return &InvestmentService{repo: repo, inTx: inTx}
}

// Fund is one place money is invested in, with how much has gone into it.
type Fund struct {
	ID        int64
	Name      string
	Note      *string
	Deposited int64 // VND put in so far
}

// DepositInput is money put into a fund. With TransactionID it is part of
// that invest transaction, dated by it; without, it was recorded by hand
// (money put in before the book, or cash) on DepositedOn.
type DepositInput struct {
	FundID        int64
	TransactionID *int64    // nil: recorded by hand
	Amount        int64     // positive VND
	DepositedOn   time.Time // used only when recorded by hand
	Note          *string   // optional
}

// CreateFund stores a new fund and returns its id. The name is trimmed; a
// name already used, in any letter case, is ErrFundExists.
func (s *InvestmentService) CreateFund(ctx context.Context, name string, note *string) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxFundNameLength {
		return 0, ErrInvalidFund
	}
	arg := repository.CreateFundParams{Name: name}
	if note != nil {
		n, err := cleanNote(*note)
		if err != nil {
			return 0, err
		}
		arg.Note = sql.NullString{String: n, Valid: n != ""}
	}
	res, err := s.repo.CreateFund(ctx, arg)
	if repository.IsDuplicateKey(err) {
		return 0, ErrFundExists
	}
	if err != nil {
		return 0, fmt.Errorf("create fund: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create fund: %w", err)
	}
	return id, nil
}

// Deposit records money put into a fund. Through a transaction, the amount
// must fit the part of it in the invest category that no other deposit uses
// yet, so the same money is never counted twice.
func (s *InvestmentService) Deposit(ctx context.Context, in DepositInput) error {
	if in.Amount <= 0 || (in.TransactionID == nil && in.DepositedOn.IsZero()) {
		return ErrInvalidDeposit
	}
	arg := repository.CreateDepositParams{FundID: in.FundID, Amount: in.Amount, DepositedOn: in.DepositedOn}
	if in.Note != nil {
		note, err := cleanNote(*in.Note)
		if err != nil {
			return err
		}
		arg.Note = sql.NullString{String: note, Valid: note != ""}
	}
	return s.inTx(ctx, func(r InvestmentRepo) error {
		// Lock the transaction first, then the fund, in the same order as
		// DebtService.Pay, so two requests cannot deadlock.
		if in.TransactionID != nil {
			day, err := r.GetTransactionDateForUpdate(ctx, *in.TransactionID)
			if err != nil {
				if errors.Is(err, sql.ErrNoRows) {
					return ErrNotFound
				}
				return fmt.Errorf("lock transaction %d: %w", *in.TransactionID, err)
			}
			arg.TransactionID = sql.NullInt64{Int64: *in.TransactionID, Valid: true}
			arg.DepositedOn = day
		}
		if _, err := r.GetFundForUpdate(ctx, in.FundID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return fmt.Errorf("lock fund %d: %w", in.FundID, err)
		}

		if in.TransactionID != nil {
			portion, err := r.InvestPortionOfTransaction(ctx, *in.TransactionID)
			if err != nil {
				return fmt.Errorf("invest part of transaction %d: %w", *in.TransactionID, err)
			}
			used, err := r.SumDepositsForTransaction(ctx, arg.TransactionID)
			if err != nil {
				return fmt.Errorf("deposits of transaction %d: %w", *in.TransactionID, err)
			}
			if in.Amount > portion-used {
				return ErrNoInvestPart
			}
		}

		err := r.CreateDeposit(ctx, arg)
		if repository.IsDuplicateKey(err) {
			return ErrDepositExists
		}
		if err != nil {
			return fmt.Errorf("create deposit: %w", err)
		}
		return nil
	})
}

// Funds lists every fund by name with how much went into it, and the total
// over all funds.
func (s *InvestmentService) Funds(ctx context.Context) ([]Fund, int64, error) {
	rows, err := s.repo.ListFundTotals(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("list fund totals: %w", err)
	}
	funds := make([]Fund, 0, len(rows))
	var total int64
	for _, r := range rows {
		f := Fund{ID: r.ID, Name: r.Name, Deposited: r.Deposited}
		if r.Note.Valid {
			f.Note = &r.Note.String
		}
		funds = append(funds, f)
		total += r.Deposited
	}
	return funds, total, nil
}

// DepositableTransactions lists the newest invest transactions with a part
// not yet put into any fund, with how much of each is free.
func (s *InvestmentService) DepositableTransactions(ctx context.Context) ([]TransactionChoice, error) {
	rows, err := s.repo.ListDepositableTransactions(ctx, maxPayableTransactions)
	if err != nil {
		return nil, fmt.Errorf("list depositable transactions: %w", err)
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
