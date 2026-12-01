package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/vinhnguyenbese-dev/finance-api/internal/importer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// ImportMail stores the Vietcombank transfer receipts among mails as
// transactions from source "email", each keyed by its mail ID. Other mails
// are skipped silently; a receipt that cannot be read is reported in
// ImportResult.Errors, with Line = its position in mails, from 1. Only a
// database failure returns an error, so the caller can read the same mails
// again later.
func (s *ImportService) ImportMail(ctx context.Context, mails []Mail) (ImportResult, error) {
	res := ImportResult{Errors: []RowError{}}
	var rows []importer.Row
	for i, m := range mails {
		row, err := importer.ParseVCBReceipt(m.HTML)
		switch {
		case errors.Is(err, importer.ErrNotReceipt):
			continue
		case err != nil:
			res.Errors = append(res.Errors, RowError{Line: i + 1, Message: fmt.Sprintf("mail %s: %v", m.ID, err)})
			continue
		}
		row.Line, row.Ref = i+1, m.ID
		rows = append(rows, row)
	}
	return res, s.store(ctx, rows, string(repository.TransactionsSourceEmail), &res)
}
