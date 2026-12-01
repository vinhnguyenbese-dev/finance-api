package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// receiptHTML is a short transfer receipt in the layout of the Vietcombank
// emails; internal/importer/testdata has the full one.
func receiptHTML(order string) string {
	row := func(label, value string) string {
		return "<tr><td><b>" + label + "</b><br><i>English</i></td><td>" + value + "</td></tr>"
	}
	return "<html><body><table><tr><td><b>Biên lai chuyển tiền qua tài khoản</b></td></tr>" +
		row("Ngày, giờ giao dịch", "23:58 Thứ Hai 30/11/2026") +
		row("Số lệnh giao dịch", order) +
		row("Tên người hưởng", "TRAN THI B") +
		row("Số tiền", "5,000 VND") +
		row("Nội dung chuyển tiền", "NGUYEN VAN A chuyen tien") +
		"</table></body></html>"
}

func TestImportMail(t *testing.T) {
	repo := newFakeRepo()
	svc := NewImportService(newTestService(repo, nil))
	res, err := svc.ImportMail(context.Background(), []Mail{
		{ID: "m1", HTML: receiptHTML("12345678901")},
		{ID: "m2", HTML: receiptHTML("12345678901")}, // the same receipt in another mail
		{ID: "m3", HTML: "<p>Mã OTP của Quý khách là 000000</p>"},
		{ID: "m4", HTML: receiptHTML("")}, // a receipt without its order number
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 1 || res.Skipped != 1 || len(res.Errors) != 1 {
		t.Fatalf("result = %+v, want 1 imported, 1 skipped, 1 error", res)
	}
	if e := res.Errors[0]; e.Line != 4 || !strings.Contains(e.Message, "m4") {
		t.Errorf("error = %+v, want line 4 naming mail m4", e)
	}
	if len(repo.rows) != 1 {
		t.Fatalf("stored %d rows, want 1", len(repo.rows))
	}
	for _, r := range repo.rows {
		if r.Source != repository.TransactionsSourceEmail || r.ExternalRef.String != "m1" ||
			r.BankRef.String != "12345678901" || r.Amount != -5000 || r.Counterparty.String != "TRAN THI B" {
			t.Errorf("stored %+v", r)
		}
	}
}

// The statement was imported first: the receipt for the same order is skipped.
func TestImportMailSkipsOrderFromStatement(t *testing.T) {
	ctx := context.Background()
	txs := newTestService(newFakeRepo(), nil)
	if _, err := txs.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-30"), Amount: -5000,
		Description: "MBVCB.12345678901.6334ABC.NGUYEN VAN A chuyen tien", Source: FormatXLSX,
		ExternalRef: "5416 - 61797", BankRef: "12345678901"}); err != nil {
		t.Fatal(err)
	}
	res, err := NewImportService(txs).ImportMail(ctx, []Mail{{ID: "m1", HTML: receiptHTML("12345678901")}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Imported != 0 || res.Skipped != 1 {
		t.Fatalf("result = %+v, want 0 imported and 1 skipped", res)
	}
}

// A database failure is returned, so the caller keeps its checkpoint and
// reads the same mails again.
func TestImportMailDatabaseDown(t *testing.T) {
	repo := newFakeRepo()
	repo.failWith = errors.New("connection refused")
	_, err := NewImportService(newTestService(repo, nil)).ImportMail(context.Background(),
		[]Mail{{ID: "m1", HTML: receiptHTML("12345678901")}})
	if err == nil || isValidationError(err) {
		t.Errorf("err = %v, want the database error", err)
	}
}
