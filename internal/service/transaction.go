// Package service holds the business rules of finance-api.
//
// It must not import Gin or any HTTP type: the same services will later be
// called directly by a desktop app. Dependencies come in as small interfaces
// declared here, so tests can pass fakes.
package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vinhnguyenbese-dev/finance-api/internal/categorizer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// TransactionRepo is what TransactionService needs from the database.
// *repository.Queries satisfies it without any adapter.
type TransactionRepo interface {
	CreateTransaction(ctx context.Context, arg repository.CreateTransactionParams) (sql.Result, error)
	GetTransaction(ctx context.Context, id int64) (repository.Transaction, error)
	ListTransactionsByDateRange(ctx context.Context, arg repository.ListTransactionsByDateRangeParams) ([]repository.Transaction, error)
	UpdateTransactionCategory(ctx context.Context, arg repository.UpdateTransactionCategoryParams) error
	DeleteTransaction(ctx context.Context, id int64) (int64, error)
	UpsertCategoryRule(ctx context.Context, arg repository.UpsertCategoryRuleParams) error
	GetCategoryByCode(ctx context.Context, code string) (repository.Category, error)
	ListCategories(ctx context.Context) ([]repository.Category, error)
	CreateSplit(ctx context.Context, arg repository.CreateSplitParams) error
	DeleteSplits(ctx context.Context, transactionID int64) error
	ListSplitsByTransaction(ctx context.Context, transactionID int64) ([]repository.TransactionSplit, error)
	ListSplitsByDateRange(ctx context.Context, arg repository.ListSplitsByDateRangeParams) ([]repository.TransactionSplit, error)
}

// TxFunc runs fn inside one database transaction: everything fn does through
// the TransactionRepo it receives is committed together or not at all.
type TxFunc func(ctx context.Context, fn func(TransactionRepo) error) error

// Category is a reporting bucket such as "Ăn uống".
type Category struct {
	ID   int64
	Code string // fixed code used by Go code: food, move, ...
	Name string // display name
}

// Transaction is the service's view of a stored transaction.
// Optional fields are pointers (nil = no value) instead of sql.Null* types.
type Transaction struct {
	ID            int64
	OccurredAt    time.Time
	Amount        int64 // VND; negative = expense, positive = income
	Description   string
	Counterparty  *string
	CategoryID    *int64
	Source        string
	ExternalRef   *string
	UserCorrected bool
	CreatedAt     time.Time
	Note          *string // the user's note: what the money was for
	Splits        []Split // parts split off into other categories; nil when not split
}

// MaxNoteLength is the longest note the user can write, in characters
// (column transactions.note is VARCHAR(255)).
const MaxNoteLength = 255

// maxTextLength is the longest description or counterparty, in characters
// (both columns are VARCHAR(255)). Checking it here turns a too-long bank
// text into a row error instead of a database error.
const maxTextLength = 255

// CreateTransactionInput is the data needed to record one transaction.
type CreateTransactionInput struct {
	OccurredAt   time.Time
	Amount       int64
	Description  string
	Counterparty string // optional
	CategoryCode string // optional; empty = uncategorized
	Source       string // manual, csv, xlsx or email; empty means manual
	ExternalRef  string // optional; statement document number or mail id
	Note         string // optional; what the money was for
	BankRef      string // optional; the bank's order number, unique across sources
}

// TransactionService records and lists transactions.
type TransactionService struct {
	repo        TransactionRepo
	inTx        TxFunc
	categorizer categorizer.Categorizer
}

// NewTransactionService returns a TransactionService backed by repo.
// inTx runs multi-step updates atomically. cat guesses the category of new
// transactions that come without one; nil turns that off.
func NewTransactionService(repo TransactionRepo, inTx TxFunc, cat categorizer.Categorizer) *TransactionService {
	return &TransactionService{repo: repo, inTx: inTx, categorizer: cat}
}

// Create validates in, stores it and returns the stored transaction.
func (s *TransactionService) Create(ctx context.Context, in CreateTransactionInput) (Transaction, error) {
	source, err := validate(&in)
	if err != nil {
		return Transaction{}, err
	}

	if in.CategoryCode == "" {
		in.CategoryCode = s.guessCategory(ctx, in).Code
	}

	note, err := cleanNote(in.Note)
	if err != nil {
		return Transaction{}, err
	}

	var categoryID sql.NullInt64
	if in.CategoryCode != "" {
		id, err := s.categoryID(ctx, in.CategoryCode)
		if err != nil {
			return Transaction{}, err
		}
		categoryID = sql.NullInt64{Int64: id, Valid: true}
	}

	res, err := s.repo.CreateTransaction(ctx, repository.CreateTransactionParams{
		OccurredAt:   in.OccurredAt,
		Amount:       in.Amount,
		Description:  in.Description,
		Counterparty: nullString(in.Counterparty),
		CategoryID:   categoryID,
		Source:       source,
		ExternalRef:  nullString(in.ExternalRef),
		Note:         nullString(note),
		BankRef:      nullString(in.BankRef),
	})
	if err != nil {
		if repository.IsDuplicateKey(err) {
			return Transaction{}, ErrDuplicate
		}
		return Transaction{}, fmt.Errorf("create transaction: %w", err)
	}

	id, err := res.LastInsertId()
	if err != nil {
		return Transaction{}, fmt.Errorf("read new transaction id: %w", err)
	}
	return s.Get(ctx, id)
}

// Get returns one transaction, or ErrNotFound.
func (s *TransactionService) Get(ctx context.Context, id int64) (Transaction, error) {
	row, err := s.repo.GetTransaction(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return Transaction{}, ErrNotFound
	}
	if err != nil {
		return Transaction{}, fmt.Errorf("get transaction %d: %w", id, err)
	}
	splits, err := s.repo.ListSplitsByTransaction(ctx, id)
	if err != nil {
		return Transaction{}, fmt.Errorf("list splits of transaction %d: %w", id, err)
	}
	tx := toTransaction(row)
	tx.Splits = toSplits(splits)
	return tx, nil
}

// Delete removes transaction id, for one added by mistake; ErrNotFound when
// there is none. A rule learned from it stays: rules belong to the
// counterparty, not to one transaction.
func (s *TransactionService) Delete(ctx context.Context, id int64) error {
	n, err := s.repo.DeleteTransaction(ctx, id)
	if err != nil {
		return fmt.Errorf("delete transaction %d: %w", id, err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// ListByMonth returns the transactions of the month that contains month,
// oldest first. A month without data gives an empty, non-nil slice.
func (s *TransactionService) ListByMonth(ctx context.Context, month time.Time) ([]Transaction, error) {
	from, to := MonthRange(month)
	rows, err := s.repo.ListTransactionsByDateRange(ctx, repository.ListTransactionsByDateRangeParams{
		FromDate: from,
		ToDate:   to,
	})
	if err != nil {
		return nil, fmt.Errorf("list transactions %s: %w", from.Format("2006-01"), err)
	}
	// One query for the parts of the whole month, not one per transaction.
	splitRows, err := s.repo.ListSplitsByDateRange(ctx, repository.ListSplitsByDateRangeParams{
		FromDate: from,
		ToDate:   to,
	})
	if err != nil {
		return nil, fmt.Errorf("list splits %s: %w", from.Format("2006-01"), err)
	}
	byTx := map[int64][]repository.TransactionSplit{}
	for _, r := range splitRows {
		byTx[r.TransactionID] = append(byTx[r.TransactionID], r)
	}

	out := make([]Transaction, 0, len(rows))
	for _, r := range rows {
		tx := toTransaction(r)
		tx.Splits = toSplits(byTx[r.ID])
		out = append(out, tx)
	}
	return out, nil
}

// UpdateCategory sets the category of transaction id, marks it as corrected
// by the user and learns the rule "this counterparty -> this category", so
// the next transaction from the same counterparty gets the same category.
// Both writes happen in one database transaction. note says what the money
// was for ("ăn trưa với khách"); an empty note clears the stored one.
func (s *TransactionService) UpdateCategory(ctx context.Context, id int64, code, note string) (Transaction, error) {
	code = strings.TrimSpace(code)
	note, err := cleanNote(note)
	if err != nil {
		return Transaction{}, err
	}
	categoryID, err := s.categoryID(ctx, code)
	if err != nil {
		return Transaction{}, err
	}

	err = s.inTx(ctx, func(repo TransactionRepo) error {
		row, err := repo.GetTransaction(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get transaction %d: %w", id, err)
		}

		err = repo.UpdateTransactionCategory(ctx, repository.UpdateTransactionCategoryParams{
			CategoryID: sql.NullInt64{Int64: categoryID, Valid: true},
			Note:       nullString(note),
			ID:         id,
		})
		if err != nil {
			return fmt.Errorf("update category of transaction %d: %w", id, err)
		}

		key := categorizer.NormalizeCounterparty(row.Counterparty.String)
		if key == "" {
			return nil // no counterparty: nothing to learn
		}
		err = repo.UpsertCategoryRule(ctx, repository.UpsertCategoryRuleParams{Counterparty: key, CategoryID: categoryID})
		if err != nil {
			return fmt.Errorf("learn rule for %q: %w", key, err)
		}
		return nil
	})
	if err != nil {
		return Transaction{}, err
	}
	return s.Get(ctx, id)
}

// Categories returns every category, in creation order.
func (s *TransactionService) Categories(ctx context.Context) ([]Category, error) {
	rows, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}
	out := make([]Category, 0, len(rows))
	for _, r := range rows {
		out = append(out, Category{ID: r.ID, Code: r.Code, Name: r.Name})
	}
	return out, nil
}

// guessCategory asks the categorizer for a category. A failing categorizer
// never fails the request: the transaction stays uncategorized.
func (s *TransactionService) guessCategory(ctx context.Context, in CreateTransactionInput) categorizer.Result {
	if s.categorizer == nil {
		return categorizer.Result{}
	}
	res, err := s.categorizer.Categorize(ctx, categorizer.Input{
		Description:  in.Description,
		Counterparty: in.Counterparty,
	})
	if err != nil {
		slog.WarnContext(ctx, "categorizer failed, leaving transaction uncategorized", "err", err)
		return categorizer.Result{}
	}
	return res
}

// categoryID resolves a category code such as "food" to its id.
func (s *TransactionService) categoryID(ctx context.Context, code string) (int64, error) {
	c, err := s.repo.GetCategoryByCode(ctx, code)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("%w: %q", ErrUnknownCategory, code)
	}
	if err != nil {
		return 0, fmt.Errorf("get category %q: %w", code, err)
	}
	return c.ID, nil
}

// cleanNote trims the user's note and checks it is at most MaxNoteLength
// characters. An empty note clears the stored one.
func cleanNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > MaxNoteLength {
		return "", ErrInvalidNote
	}
	return note, nil
}

// MonthRange returns [first day of t's month, first day of the next month).
func MonthRange(t time.Time) (from, to time.Time) {
	from = time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	return from, from.AddDate(0, 1, 0)
}

// validate trims in, checks the business rules and returns the source enum.
func validate(in *CreateTransactionInput) (repository.TransactionsSource, error) {
	in.Description = strings.TrimSpace(in.Description)
	in.Counterparty = strings.TrimSpace(in.Counterparty)
	in.CategoryCode = strings.TrimSpace(in.CategoryCode)
	in.ExternalRef = strings.TrimSpace(in.ExternalRef)
	in.BankRef = strings.TrimSpace(in.BankRef)

	switch {
	case in.Amount == 0:
		return "", ErrInvalidAmount
	case in.OccurredAt.IsZero():
		return "", ErrInvalidDate
	case in.Description == "":
		return "", ErrInvalidDescription
	case utf8.RuneCountInString(in.Description) > maxTextLength:
		return "", fmt.Errorf("%w: description is longer than %d characters", ErrInvalidInput, maxTextLength)
	case utf8.RuneCountInString(in.Counterparty) > maxTextLength:
		return "", fmt.Errorf("%w: counterparty is longer than %d characters", ErrInvalidInput, maxTextLength)
	}

	switch src := repository.TransactionsSource(in.Source); src {
	case "":
		return repository.TransactionsSourceManual, nil
	case repository.TransactionsSourceManual, repository.TransactionsSourceCsv, repository.TransactionsSourceXlsx,
		repository.TransactionsSourceEmail:
		return src, nil
	default:
		return "", ErrInvalidSource
	}
}

func toTransaction(r repository.Transaction) Transaction {
	return Transaction{
		ID:            r.ID,
		OccurredAt:    r.OccurredAt,
		Amount:        r.Amount,
		Description:   r.Description,
		Counterparty:  ptrString(r.Counterparty),
		CategoryID:    ptrInt64(r.CategoryID),
		Source:        string(r.Source),
		ExternalRef:   ptrString(r.ExternalRef),
		UserCorrected: r.UserCorrected,
		CreatedAt:     r.CreatedAt,
		Note:          ptrString(r.Note),
	}
}

func nullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: s != ""}
}

func ptrString(n sql.NullString) *string {
	if !n.Valid {
		return nil
	}
	return &n.String
}

func ptrInt64(n sql.NullInt64) *int64 {
	if !n.Valid {
		return nil
	}
	return &n.Int64
}
