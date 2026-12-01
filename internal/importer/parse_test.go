package importer

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseAmount(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr bool
	}{
		{in: "1.250.000", want: 1250000},
		{in: "-1,250,000", want: -1250000},
		{in: "45000", want: 45000},
		{in: "(45,000)", want: -45000},
		{in: "+15.000.000", want: 15000000},
		{in: "1,250,000.00", want: 1250000},
		{in: "1.250.000,00", want: 1250000},
		{in: "45.000 VND", want: 45000},
		{in: "45.000đ", want: 45000},
		{in: " 9 223 372 036 854 775 807 ", want: 9223372036854775807},
		{in: "1,5", wantErr: true},          // half a đồng
		{in: "1.250,000.00", wantErr: true}, // mixed separators
		{in: "12,34,567", wantErr: true},    // wrong grouping
		{in: "abc", wantErr: true},
		{in: "", wantErr: true},
		{in: "99999999999999999999", wantErr: true}, // overflows int64
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, err := ParseAmount(tt.in)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

func TestParseDate(t *testing.T) {
	want := time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC)
	for _, in := range []string{"05/11/2026", "5/11/2026", "2026-11-05", "05-11-2026"} {
		got, err := ParseDate(in)
		if err != nil || !got.Equal(want) {
			t.Errorf("ParseDate(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "31/02/2026", "2026/11/05", "hôm qua"} {
		if _, err := ParseDate(in); err == nil {
			t.Errorf("ParseDate(%q) should fail", in)
		}
	}
}

// utf8BOMString is the UTF-8 byte order mark that Excel puts at the start of a CSV.
const utf8BOMString = "\xEF\xBB\xBF"

func TestReadCSV(t *testing.T) {
	const file = utf8BOMString + `Ngày,Mô tả,Đối tác,Số tiền,Số CT
05/11/2026,CTY TNHH DEMO chi luong,CTY TNHH DEMO,"15,000,000",CT001
06/11/2026,GRAB*TRIP,GRAB,-38.000,CT002
07/11/2026,Tien ao,,"1,5",CT003
32/11/2026,Ngay sai,,-1000,CT004
08/11/2026,CIRCLE K,CIRCLE K,-45000,CT005
`
	rows, rowErrs, err := ReadCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3: %+v", len(rows), rows)
	}
	if rows[0].Amount != 15000000 || rows[0].Ref != "CT001" || rows[0].Counterparty != "CTY TNHH DEMO" {
		t.Errorf("first row (BOM must not break the header) = %+v", rows[0])
	}
	if rows[1].Amount != -38000 {
		t.Errorf("second row amount = %d", rows[1].Amount)
	}
	if len(rowErrs) != 2 || rowErrs[0].Line != 4 || rowErrs[1].Line != 5 {
		t.Fatalf("row errors = %v, want lines 4 and 5", rowErrs)
	}
}

func TestReadCSVDebitCreditWithPreambleAndFooter(t *testing.T) {
	const file = `NGAN HANG DEMO;;;
Sao ke tai khoan;;;
;;;
Ngay giao dich;Noi dung;Ghi no;Ghi co
01/11/2026;Rut tien;500.000;
02/11/2026;Nhan tien;;1.000.000
;;;
Tong cong;;500.000;1.000.000
`
	rows, rowErrs, err := ReadCSV(strings.NewReader(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(rowErrs) != 0 {
		t.Fatalf("row errors = %v", rowErrs)
	}
	if len(rows) != 2 || rows[0].Amount != -500000 || rows[1].Amount != 1000000 {
		t.Fatalf("rows = %+v, want -500000 then 1000000 (footer ignored)", rows)
	}
}

func TestParseRecordsDateAndRefInOneCell(t *testing.T) {
	rows, _, err := ParseRecords([]Record{
		{Line: 1, Fields: []string{"Ngày / Số CT", "Mô tả", "Ghi nợ", "Ghi có"}},
		{Line: 2, Fields: []string{"03/11/2026\n5213.12345", "MOMO CashIn", "200,000", ""}},
	})
	if err != nil || len(rows) != 1 {
		t.Fatalf("rows = %+v, err = %v", rows, err)
	}
	if rows[0].Ref != "5213.12345" || rows[0].Amount != -200000 {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestCounterpartyFromText(t *testing.T) {
	const out = "MBVCB.1234567890.ABC123.NGUYEN VAN A chuyen tien.CT tu 0011001234567 NGUYEN VAN A toi 1903456789012 TRAN THI B tai TECHCOMBANK"
	tests := []struct {
		name   string
		desc   string
		amount int64
		want   string
	}{
		{name: "money out: the receiver", desc: out, amount: -5000, want: "TRAN THI B"},
		{name: "money in: the sender", desc: out, amount: 5000, want: "NGUYEN VAN A"},
		{name: "same bank, no tai", desc: "CT tu 001 NGUYEN VAN A toi 002 LE VAN C", amount: -1000, want: "LE VAN C"},
		{name: "upper-case TAI is part of a name", desc: "CT tu 001 NGUYEN VAN A toi 002 NGUYEN VAN TAI tai VCB", amount: -1000, want: "NGUYEN VAN TAI"},
		{name: "not a transfer", desc: "Ecom.SHOPEE.thanh toan don hang", amount: -1000, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := counterpartyFromText(tt.desc, tt.amount); got != tt.want {
				t.Errorf("counterpartyFromText() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestParseRecordsCounterparty(t *testing.T) {
	transfer := "NGUYEN VAN A chuyen tien.CT tu 001 NGUYEN VAN A toi 002 TRAN THI B tai TECHCOMBANK"
	tests := []struct {
		name   string
		header []string
		fields []string
		want   string
	}{
		{name: "no counterparty column: taken from the text",
			header: []string{"Ngày", "Nội dung", "Ghi nợ", "Ghi có"},
			fields: []string{"30/11/2026", transfer, "5,000", ""}, want: "TRAN THI B"},
		{name: "the column wins over the text",
			header: []string{"Ngày", "Nội dung", "Đối tác", "Ghi nợ", "Ghi có"},
			fields: []string{"30/11/2026", transfer, "TRAN B", "5,000", ""}, want: "TRAN B"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rows, _, err := ParseRecords([]Record{{Line: 1, Fields: tt.header}, {Line: 2, Fields: tt.fields}})
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows = %+v, err = %v", rows, err)
			}
			if rows[0].Counterparty != tt.want {
				t.Errorf("Counterparty = %q, want %q", rows[0].Counterparty, tt.want)
			}
		})
	}
}

func TestParseRecordsBankRef(t *testing.T) {
	tests := []struct {
		desc string
		want string
	}{
		{desc: "MBVCB.12345678901.6334ABC.NGUYEN VAN A chuyen tien", want: "12345678901"},
		{desc: "Ecom.SHOPEE.thanh toan", want: ""},
		{desc: "MBVCB.notanumber.X", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.desc, func(t *testing.T) {
			rows, _, err := ParseRecords([]Record{
				{Line: 1, Fields: []string{"Ngày", "Nội dung", "Ghi nợ", "Ghi có"}},
				{Line: 2, Fields: []string{"30/11/2026", tt.desc, "5,000", ""}},
			})
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows = %+v, err = %v", rows, err)
			}
			if rows[0].BankRef != tt.want {
				t.Errorf("BankRef = %q, want %q", rows[0].BankRef, tt.want)
			}
		})
	}
}

func TestReadCSVNoHeader(t *testing.T) {
	_, _, err := ReadCSV(strings.NewReader("a,b,c\n1,2,3\n"))
	if !errors.Is(err, ErrNoHeader) {
		t.Fatalf("err = %v, want ErrNoHeader", err)
	}
}
