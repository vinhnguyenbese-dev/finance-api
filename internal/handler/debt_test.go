package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// webDebts is a DebtService fake: Ba's two loans and two transfers that can
// still pay one, and it remembers what the forms sent.
type webDebts struct {
	err     error
	created *service.CreateDebtInput
	paid    string // "debtID transactionID amount", transactionID "-" and then "paidOn note" when paid by hand
}

func (f *webDebts) CreateDebt(_ context.Context, in service.CreateDebtInput) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.created = &in
	return 3, nil
}

func (f *webDebts) Pay(_ context.Context, in service.PayInput) error {
	if f.err != nil {
		return f.err
	}
	if in.TransactionID != nil {
		f.paid = fmt.Sprintf("%d %d %d", in.DebtID, *in.TransactionID, in.Amount)
		return nil
	}
	note := ""
	if in.Note != nil {
		note = *in.Note
	}
	f.paid = fmt.Sprintf("%d - %d %s %s", in.DebtID, in.Amount, in.PaidOn.Format(dateLayout), note)
	return nil
}

// Balances: Ba lent 300k on 1/10 (200k paid back) and 500k on 1/11 (100k
// paid back); Mẹ's 200k loan of 15/9 is paid off.
func (f *webDebts) Balances(context.Context) ([]service.LenderDebts, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []service.LenderDebts{
		{Lender: "Ba", Remaining: 500_000, Debts: []service.Debt{
			{ID: 1, Lender: "Ba", Principal: 300_000, BorrowedOn: day("2026-10-01"), Paid: 200_000, Remaining: 100_000},
			{ID: 2, Lender: "Ba", Principal: 500_000, BorrowedOn: day("2026-11-01"), Paid: 100_000, Remaining: 400_000},
		}},
		{Lender: "Mẹ", Remaining: 0, Debts: []service.Debt{
			{ID: 4, Lender: "Mẹ", Principal: 200_000, BorrowedOn: day("2026-09-15"), Paid: 200_000, Remaining: 0},
		}},
	}, nil
}

func (f *webDebts) PayableTransactions(context.Context) ([]service.TransactionChoice, error) {
	return []service.TransactionChoice{
		{ID: 10, OccurredAt: day("2026-11-20"), Description: "CK tra Ba", Counterparty: "NGUYEN VAN BA", Amount: 300_000},
		{ID: 11, OccurredAt: day("2026-11-02"), Description: "<b>tra no</b> MBVCB.16954327379.6313BFTVGLFN85RE.NGUYEN HOANG BAO VINH chuyen tien", Amount: 50_000},
	}, nil
}

func (f *webDebts) BorrowTransactions(context.Context) ([]service.TransactionChoice, error) {
	return []service.TransactionChoice{
		{ID: 21, OccurredAt: day("2026-11-01"), Description: "NGUYEN VAN BA chuyen tien cho con", Counterparty: "NGUYEN VAN BA", Amount: 500_000},
	}, nil
}

func day(s string) time.Time {
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		panic(err)
	}
	return t
}

func newDebtRouter(d *webDebts) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewWebHandler(sampleWebTx(), webStats{}, webImport{}, d, &webInvest{})
	h.now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	r := gin.New()
	r.GET("/ui/debts", h.Debts)
	r.POST("/ui/debts", h.CreateDebt)
	r.POST("/ui/debts/pay", h.PayDebt)
	return r
}

func TestWebDebtsPage(t *testing.T) {
	w := httptest.NewRecorder()
	newDebtRouter(&webDebts{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ui/debts?month=2026-11", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{
		current("/ui/debts?month=2026-11"),
		"500.000" + nbsp + "₫",     // total still owed, and Ba's
		"100.000" + nbsp + "₫",     // loan 1 left
		"400.000" + nbsp + "₫",     // loan 2 left
		"01/10/2026", "01/11/2026", // the loans' dates
		"Đã trả xong",                 // Mẹ's loan
		`<option value="1" selected>`, // the oldest loan still owed is picked
		`<option value="2">`,
		`name="transaction_id" value="10" checked`,           // the newest transfer is picked
		`name="transaction_id" value="manual"`,               // or paid by hand
		"6313BFTVGLFN85RE.NGUYEN HOANG BAO VINH chuyen tien", // the whole description, not cut
		`<details class="picker" id="pay-picker">`,           // the transfers fold into a dropdown
		`<details class="picker" id="borrow-picker">`,
		`name="transaction_id" value="none" checked`,   // a new loan is tied to nothing by default
		`name="transaction_id" value="21"`,             // money Ba sent can be picked
		"&lt;b&gt;tra no&lt;/b&gt;",                    // descriptions are escaped
		`action="/ui/debts"`, `action="/ui/debts/pay"`, // both forms
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if strings.Contains(body, `<option value="4"`) {
		t.Error("a paid-off loan is offered in the payment form")
	}
}

func TestWebCreateDebt(t *testing.T) {
	valid := url.Values{"lender": {"Mẹ"}, "principal": {"500.000"}, "borrowed_on": {"2026-12-01"}, "note": {"học phí"}}
	with := func(k, v string) url.Values {
		out := url.Values{}
		for key, vs := range valid {
			out[key] = vs
		}
		out.Set(k, v)
		return out
	}
	tests := []struct {
		name       string
		form       url.Values
		err        error
		wantStatus int
		wantBody   string
		wantTx     int64 // the transaction the loan is tied to; 0 = none
	}{
		{name: "valid", form: valid, wantStatus: http.StatusSeeOther},
		{name: "from a transaction, no date needed", form: with("transaction_id", "21"), wantStatus: http.StatusSeeOther, wantTx: 21},
		{name: "amount not a number", form: with("principal", "năm trăm"), wantStatus: http.StatusBadRequest, wantBody: "Nhập số tiền bằng đồng"},
		{name: "no date", form: with("borrowed_on", ""), wantStatus: http.StatusBadRequest, wantBody: "Hãy chọn ngày vay"},
		{name: "unknown transaction", form: with("transaction_id", "21"), err: service.ErrNotFound, wantStatus: http.StatusNotFound, wantBody: "Không tìm thấy"},
		{name: "service rejects", form: valid, err: service.ErrInvalidDebt, wantStatus: http.StatusBadRequest, wantBody: "Hãy nhập người cho vay"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &webDebts{err: tt.err}
			w := httptest.NewRecorder()
			newDebtRouter(d).ServeHTTP(w, formRequest("/ui/debts", tt.form))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body:\n%s", w.Code, tt.wantStatus, w.Body)
			}
			if tt.wantStatus == http.StatusSeeOther {
				if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/ui/debts?") || !strings.Contains(loc, "done=debt-added") {
					t.Errorf("Location = %q, want the debts page with done=debt-added", loc)
				}
				in := d.created
				if in == nil || in.Lender != "Mẹ" || in.Principal != 500_000 || !in.BorrowedOn.Equal(day("2026-12-01")) || in.Note == nil || *in.Note != "học phí" {
					t.Errorf("created %+v, want Mẹ, 500000 on 2026-12-01 with the note", in)
				}
				if got := in.TransactionID; (got == nil) != (tt.wantTx == 0) || (got != nil && *got != tt.wantTx) {
					t.Errorf("tied to transaction %v, want %d", got, tt.wantTx)
				}
				return
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body lacks %q", tt.wantBody)
			}
			if !strings.Contains(w.Body.String(), `value="Mẹ"`) {
				t.Error("the lender typed is lost after a mistake")
			}
		})
	}
}

func TestWebPayDebt(t *testing.T) {
	valid := url.Values{"debt_id": {"1"}, "transaction_id": {"10"}, "amount": {"100.000"}}
	tests := []struct {
		name       string
		form       url.Values
		err        error
		wantStatus int
		wantBody   string
		wantPaid   string // "" means the linked payment of valid
	}{
		{name: "valid", form: valid, wantStatus: http.StatusSeeOther},
		{name: "paid by hand", form: url.Values{"debt_id": {"1"}, "transaction_id": {"manual"}, "amount": {"100.000"}, "paid_on": {"2026-12-01"}, "note": {"tiền mặt"}},
			wantStatus: http.StatusSeeOther, wantPaid: "1 - 100000 2026-12-01 tiền mặt"},
		{name: "by hand without a date", form: url.Values{"debt_id": {"1"}, "transaction_id": {"manual"}, "amount": {"1"}}, wantStatus: http.StatusBadRequest, wantBody: "Hãy chọn ngày trả"},
		{name: "no loan picked", form: url.Values{"transaction_id": {"10"}, "amount": {"1"}}, wantStatus: http.StatusBadRequest, wantBody: "Hãy chọn khoản vay"},
		{name: "amount not a number", form: url.Values{"debt_id": {"1"}, "transaction_id": {"10"}, "amount": {"x"}}, wantStatus: http.StatusBadRequest, wantBody: "Nhập số tiền bằng đồng"},
		{name: "more than owed", form: valid, err: service.ErrInvalidPayment, wantStatus: http.StatusBadRequest, wantBody: "còn nợ"},
		{name: "more than the transfer's debt part", form: valid, err: service.ErrNoDebtPart, wantStatus: http.StatusBadRequest, wantBody: "phần Nợ"},
		{name: "already linked", form: valid, err: service.ErrPaymentExists, wantStatus: http.StatusConflict, wantBody: "đã được ghi"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := &webDebts{err: tt.err}
			w := httptest.NewRecorder()
			newDebtRouter(d).ServeHTTP(w, formRequest("/ui/debts/pay", tt.form))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body:\n%s", w.Code, tt.wantStatus, w.Body)
			}
			if tt.wantStatus == http.StatusSeeOther {
				if loc := w.Header().Get("Location"); !strings.Contains(loc, "done=debt-paid") {
					t.Errorf("Location = %q, want done=debt-paid", loc)
				}
				want := tt.wantPaid
				if want == "" {
					want = "1 10 100000"
				}
				if d.paid != want {
					t.Errorf("paid %q, want %q", d.paid, want)
				}
				return
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body lacks %q:\n%s", tt.wantBody, w.Body)
			}
		})
	}
}
