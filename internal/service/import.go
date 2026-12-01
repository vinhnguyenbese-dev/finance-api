package service

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/vinhnguyenbese-dev/finance-api/internal/importer"
)

// Import file formats; they double as the transactions.source value.
const (
	FormatCSV  = "csv"
	FormatXLSX = "xlsx"
)

// TransactionCreator is what ImportService needs to store one row.
// *TransactionService satisfies it.
type TransactionCreator interface {
	Create(ctx context.Context, in CreateTransactionInput) (Transaction, error)
}

// ImportResult summarizes one imported file.
type ImportResult struct {
	Imported int        // new transactions stored
	Skipped  int        // rows already imported before (same document number)
	Errors   []RowError // rows that could not be imported
}

// RowError tells which line of the file failed and why.
type RowError struct {
	Line    int
	Message string
}

// ImportService imports bank statement files.
type ImportService struct {
	tx TransactionCreator
}

// NewImportService returns an ImportService that stores rows through tx,
// so imported rows get the same validation and auto-categorization.
func NewImportService(tx TransactionCreator) *ImportService {
	return &ImportService{tx: tx}
}

// Import reads a statement in format (FormatCSV or FormatXLSX) and stores
// every good row. Bad rows are reported in ImportResult.Errors and do not
// stop the import; only an unreadable file or a database failure does.
func (s *ImportService) Import(ctx context.Context, r io.Reader, format string) (ImportResult, error) {
	var (
		rows    []importer.Row
		rowErrs []importer.RowError
		err     error
	)
	switch format {
	case FormatCSV:
		rows, rowErrs, err = importer.ReadCSV(r)
	case FormatXLSX:
		rows, rowErrs, err = importer.ReadXLSX(r)
	default:
		return ImportResult{}, fmt.Errorf("%w: unsupported file format %q, use .csv or .xlsx", ErrInvalidInput, format)
	}
	if err != nil {
		return ImportResult{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}

	res := ImportResult{Errors: []RowError{}}
	for _, e := range rowErrs {
		res.Errors = append(res.Errors, RowError{Line: e.Line, Message: e.Err.Error()})
	}
	return res, s.store(ctx, rows, format, &res)
}

// store saves rows as transactions from source and counts them in res: new
// rows as imported, rows already stored (same document or order number) as
// skipped, rows that break a business rule as errors. Only a database failure
// stops it.
func (s *ImportService) store(ctx context.Context, rows []importer.Row, source string, res *ImportResult) error {
	for _, row := range rows {
		_, err := s.tx.Create(ctx, CreateTransactionInput{
			OccurredAt:   row.OccurredAt,
			Amount:       row.Amount,
			Description:  row.Description,
			Counterparty: row.Counterparty,
			Source:       source,
			ExternalRef:  row.Ref,
			BankRef:      row.BankRef,
		})
		switch {
		case err == nil:
			res.Imported++
		case errors.Is(err, ErrDuplicate):
			res.Skipped++
		case isValidationError(err):
			res.Errors = append(res.Errors, RowError{Line: row.Line, Message: err.Error()})
		default:
			// Database down or similar: every following row would fail too.
			return fmt.Errorf("import line %d: %w", row.Line, err)
		}
	}
	return nil
}

func isValidationError(err error) bool {
	for _, target := range []error{ErrInvalidAmount, ErrInvalidDate, ErrInvalidDescription, ErrInvalidSource, ErrUnknownCategory, ErrInvalidInput} {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
