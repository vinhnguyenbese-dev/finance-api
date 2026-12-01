package importer

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func readReceipt(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseVCBReceipt(t *testing.T) {
	day := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		file string
		want Row
	}{
		{
			// 23:58 stays on the 30th; the 1,100 VND fee is not the amount.
			file: "vcb-receipt-account.html",
			want: Row{OccurredAt: day, Amount: -5000, BankRef: "12345678901",
				Counterparty: "TRAN THI B", Description: "NGUYEN VAN A chuyen tien"},
		},
		{
			// QR transfer: the debit amount, not the credit amount.
			file: "vcb-receipt-card.html",
			want: Row{OccurredAt: day, Amount: -80000, BankRef: "12345678902",
				Counterparty: "LE VAN C", Description: "W0000000001"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			got, err := ParseVCBReceipt(readReceipt(t, tt.file))
			if err != nil {
				t.Fatal(err)
			}
			if !got.OccurredAt.Equal(tt.want.OccurredAt) {
				t.Errorf("OccurredAt = %v, want %v", got.OccurredAt, tt.want.OccurredAt)
			}
			got.OccurredAt = tt.want.OccurredAt
			if got != tt.want {
				t.Errorf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestParseVCBReceiptErrors(t *testing.T) {
	account := readReceipt(t, "vcb-receipt-account.html")
	tests := []struct {
		name    string
		html    string
		wantMsg string
	}{
		{
			name:    "no order number",
			html:    strings.Replace(account, "<b>Số lệnh giao dịch</b>", "<b>Mã khác</b>", 1),
			wantMsg: "Số lệnh giao dịch",
		},
		{
			name:    "order number is not a number",
			html:    strings.Replace(account, "12345678901", "ABC-1", 1),
			wantMsg: "Số lệnh giao dịch",
		},
		{
			// Only the fee cell is left; it must not be read as the amount.
			name:    "no amount",
			html:    strings.Replace(account, "<b>Số tiền</b>", "<b>Khác</b>", 1),
			wantMsg: "Số tiền",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ParseVCBReceipt(tt.html)
			if err == nil || !strings.Contains(err.Error(), tt.wantMsg) {
				t.Fatalf("err = %v, want one mentioning %q", err, tt.wantMsg)
			}
			if errors.Is(err, ErrNotReceipt) {
				t.Error("a broken receipt is still a receipt, not ErrNotReceipt")
			}
		})
	}
}

func TestParseVCBReceiptNotReceipt(t *testing.T) {
	for _, html := range []string{
		"<html><body><p>Mã OTP của Quý khách là 000000</p></body></html>",
		"<html><body><b>XÁC NHẬN YÊU CẦU CHUYỂN TIỀN NGÀY TƯƠNG LAI</b></body></html>",
		"",
	} {
		if _, err := ParseVCBReceipt(html); !errors.Is(err, ErrNotReceipt) {
			t.Errorf("ParseVCBReceipt(%.40q) err = %v, want ErrNotReceipt", html, err)
		}
	}
}
