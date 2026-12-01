package service

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestImportServiceCSV(t *testing.T) {
	const file = `Ngày,Mô tả,Số tiền,Số CT
05/11/2026,Luong thang 10,"15,000,000",CT001
06/11/2026,GRAB*TRIP,abc,CT002
07/11/2026,CIRCLE K,-45000,CT003
`
	ctx := context.Background()
	svc := NewImportService(newTestService(newFakeRepo(), nil))

	res, err := svc.Import(ctx, strings.NewReader(file), FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 2 || res.Skipped != 0 || len(res.Errors) != 1 || res.Errors[0].Line != 3 {
		t.Fatalf("first import = %+v, want 2 imported and an error on line 3", res)
	}

	// Same file again: CT001 and CT003 are already there.
	res, err = svc.Import(ctx, strings.NewReader(file), FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 || res.Skipped != 2 {
		t.Fatalf("re-import = %+v, want 0 imported, 2 skipped", res)
	}
}

// A statement line whose order number is already stored (here from a receipt
// email) is skipped, even though its document number is new.
func TestImportServiceSkipsKnownOrderNumber(t *testing.T) {
	ctx := context.Background()
	txs := newTestService(newFakeRepo(), nil)
	if _, err := txs.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-30"), Amount: -5000,
		Description: "NGUYEN VAN A chuyen tien", Source: "email", ExternalRef: "gmail-msg-1", BankRef: "12345678901"}); err != nil {
		t.Fatal(err)
	}

	const file = `Ngày,Mô tả,Số tiền,Số CT
30/11/2026,MBVCB.12345678901.6334ABC.NGUYEN VAN A chuyen tien,-5000,5416 - 61797
30/11/2026,MBVCB.12345678902.6334ABD.NGUYEN VAN A chuyen tien,-80000,5416 - 61798
`
	res, err := NewImportService(txs).Import(ctx, strings.NewReader(file), FormatCSV)
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Skipped != 1 {
		t.Fatalf("import = %+v, want 1 imported and 1 skipped", res)
	}
}

func TestImportServiceErrors(t *testing.T) {
	ctx := context.Background()

	_, err := NewImportService(newTestService(newFakeRepo(), nil)).Import(ctx, strings.NewReader("x"), "pdf")
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("unknown format err = %v, want ErrInvalidInput", err)
	}

	_, err = NewImportService(newTestService(newFakeRepo(), nil)).Import(ctx, strings.NewReader("a,b\n1,2\n"), FormatCSV)
	if !errors.Is(err, ErrInvalidInput) {
		t.Errorf("no header err = %v, want ErrInvalidInput", err)
	}

	repo := newFakeRepo()
	repo.failWith = errors.New("connection refused")
	_, err = NewImportService(newTestService(repo, nil)).Import(ctx, strings.NewReader("Ngày,Mô tả,Số tiền\n05/11/2026,x,-1\n"), FormatCSV)
	if err == nil || errors.Is(err, ErrInvalidInput) {
		t.Errorf("db down err = %v, want a non-validation error", err)
	}
}
