package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// MaxSplits is the most parts one transaction can be split into.
const MaxSplits = 5

// Split is one part split off a transaction, in its own category. Example:
// 3,000,000 sent to mum is 2,000,000 monthly support (the transaction's own
// category) and 1,000,000 debt repayment (a Split). The transaction's category
// is the category of what is left after its splits.
type Split struct {
	CategoryID *int64  // nil when the category was deleted
	Amount     int64   // VND, same sign as the transaction
	Note       *string // what this part was for; nil when the user wrote none
}

// SplitInput is one part to split off: a category code and an amount in VND,
// always positive; Split gives it the sign of the transaction. Note is
// optional and follows the same rules as a transaction's note.
type SplitInput struct {
	CategoryCode string
	Amount       int64
	Note         string
}

// Split replaces the parts of transaction id with parts, in one database
// transaction; no parts removes the split. Every part must be positive, there
// are at most MaxSplits, and together they must stay below the transaction's
// amount, so the part left in the transaction's own category is never zero.
// A part's note is trimmed and at most MaxNoteLength characters.
// Splitting learns no rule: the same counterparty can be paid for several
// things at once, unlike a category the user picks for the whole transaction.
func (s *TransactionService) Split(ctx context.Context, id int64, parts []SplitInput) (Transaction, error) {
	if len(parts) > MaxSplits {
		return Transaction{}, ErrInvalidSplit
	}
	categoryIDs := make([]int64, len(parts))
	notes := make([]string, len(parts))
	var total int64
	for i, p := range parts {
		if p.Amount <= 0 || p.Amount > math.MaxInt64-total {
			return Transaction{}, ErrInvalidSplit
		}
		total += p.Amount
		categoryID, err := s.categoryID(ctx, strings.TrimSpace(p.CategoryCode))
		if err != nil {
			return Transaction{}, err
		}
		categoryIDs[i] = categoryID
		note, err := cleanNote(p.Note)
		if err != nil {
			return Transaction{}, err
		}
		notes[i] = note
	}

	err := s.inTx(ctx, func(repo TransactionRepo) error {
		row, err := repo.GetTransaction(ctx, id)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("get transaction %d: %w", id, err)
		}
		sign, size := int64(1), row.Amount
		if row.Amount < 0 {
			sign, size = -1, -row.Amount
		}
		if total >= size {
			return ErrInvalidSplit
		}

		if err := repo.DeleteSplits(ctx, id); err != nil {
			return fmt.Errorf("delete splits of transaction %d: %w", id, err)
		}
		for i, p := range parts {
			err := repo.CreateSplit(ctx, repository.CreateSplitParams{
				TransactionID: id,
				CategoryID:    sql.NullInt64{Int64: categoryIDs[i], Valid: true},
				Amount:        sign * p.Amount,
				Note:          nullString(notes[i]),
			})
			if err != nil {
				return fmt.Errorf("split transaction %d: %w", id, err)
			}
		}
		return nil
	})
	if err != nil {
		return Transaction{}, err
	}
	return s.Get(ctx, id)
}

// toSplits converts stored parts; no parts gives nil.
func toSplits(rows []repository.TransactionSplit) []Split {
	var out []Split
	for _, r := range rows {
		out = append(out, Split{CategoryID: ptrInt64(r.CategoryID), Amount: r.Amount, Note: ptrString(r.Note)})
	}
	return out
}
