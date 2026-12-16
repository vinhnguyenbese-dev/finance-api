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

// webInvest is an InvestmentService fake: three funds, one invest transfer
// still free to put into a fund, and it remembers what the forms sent.
type webInvest struct {
	err       error
	noFunds   bool
	created   string // "name|note"
	deposited string // "fundID transactionID amount", or "fundID - amount date note" by hand
}

func (f *webInvest) CreateFund(_ context.Context, name string, note *string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.created = name + "|"
	if note != nil {
		f.created += *note
	}
	return 4, nil
}

func (f *webInvest) Deposit(_ context.Context, in service.DepositInput) error {
	if f.err != nil {
		return f.err
	}
	if in.TransactionID != nil {
		f.deposited = fmt.Sprintf("%d %d %d", in.FundID, *in.TransactionID, in.Amount)
		return nil
	}
	note := ""
	if in.Note != nil {
		note = *in.Note
	}
	f.deposited = fmt.Sprintf("%d - %d %s %s", in.FundID, in.Amount, in.DepositedOn.Format(dateLayout), note)
	return nil
}

func (f *webInvest) Funds(context.Context) ([]service.Fund, int64, error) {
	if f.noFunds {
		return nil, 0, nil
	}
	note := "góp mỗi tháng"
	return []service.Fund{
		{ID: 1, Name: "Hụi", Note: &note, Deposited: 2_000_000},
		{ID: 2, Name: "Quỹ khẩn cấp", Deposited: 3_000_000},
		{ID: 3, Name: "Quỹ mở VN30", Deposited: 0},
	}, 5_000_000, nil
}

func (f *webInvest) DepositableTransactions(context.Context) ([]service.TransactionChoice, error) {
	return []service.TransactionChoice{
		{ID: 10, OccurredAt: day("2026-12-05"), Description: "invt quy <i>vn30</i>", Amount: 2_000_000},
	}, nil
}

func newInvestRouter(f *webInvest) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewWebHandler(sampleWebTx(), webStats{}, webImport{}, &webDebts{}, f)
	h.now = func() time.Time { return time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC) }
	r := gin.New()
	r.GET("/ui/investments", h.Investments)
	r.POST("/ui/investments", h.CreateFund)
	r.POST("/ui/investments/deposit", h.Deposit)
	return r
}

func TestWebInvestmentsPage(t *testing.T) {
	w := httptest.NewRecorder()
	newInvestRouter(&webInvest{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ui/investments?month=2026-12", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body:\n%s", w.Code, w.Body)
	}
	body := w.Body.String()
	for _, want := range []string{
		current("/ui/investments?month=2026-12"),
		"Hụi", "Quỹ khẩn cấp", "Quỹ mở VN30", "góp mỗi tháng",
		"2.000.000" + nbsp + "₫", "3.000.000" + nbsp + "₫",
		"5.000.000" + nbsp + "₫", // the total
		`<option value="1">Hụi</option>`,
		`name="transaction_id" value="10" checked`, // the newest invest transfer is picked
		`name="transaction_id" value="manual"`,     // or recorded by hand
		`<details class="picker" id="deposit-picker">`,
		"invt quy &lt;i&gt;vn30&lt;/i&gt;", // descriptions are escaped
		`action="/ui/investments"`, `action="/ui/investments/deposit"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("page lacks %q", want)
		}
	}
}

func TestWebInvestmentsPageWithoutFunds(t *testing.T) {
	w := httptest.NewRecorder()
	newInvestRouter(&webInvest{noFunds: true}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ui/investments", nil))
	body := w.Body.String()
	if strings.Contains(body, `action="/ui/investments/deposit"`) {
		t.Error("the deposit form is shown with no fund to put money into")
	}
	if !strings.Contains(body, "Tạo nguồn trước") {
		t.Error("page does not say to create a fund first")
	}
}

func TestWebCreateFund(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{name: "valid", wantStatus: http.StatusSeeOther},
		{name: "name taken", err: service.ErrFundExists, wantStatus: http.StatusConflict, wantBody: "Đã có nguồn"},
		{name: "bad name", err: service.ErrInvalidFund, wantStatus: http.StatusBadRequest, wantBody: "Hãy nhập tên nguồn"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &webInvest{err: tt.err}
			w := httptest.NewRecorder()
			form := url.Values{"name": {"Vàng"}, "note": {"mua ở tiệm"}}
			newInvestRouter(f).ServeHTTP(w, formRequest("/ui/investments", form))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body:\n%s", w.Code, tt.wantStatus, w.Body)
			}
			if tt.wantStatus == http.StatusSeeOther {
				if loc := w.Header().Get("Location"); !strings.HasPrefix(loc, "/ui/investments?") || !strings.Contains(loc, "done=fund-added") {
					t.Errorf("Location = %q, want the investments page with done=fund-added", loc)
				}
				if f.created != "Vàng|mua ở tiệm" {
					t.Errorf("created %q, want Vàng with its note", f.created)
				}
				return
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body lacks %q", tt.wantBody)
			}
			if !strings.Contains(w.Body.String(), `value="Vàng"`) {
				t.Error("the name typed is lost after a mistake")
			}
		})
	}
}

func TestWebDeposit(t *testing.T) {
	valid := url.Values{"fund_id": {"3"}, "transaction_id": {"10"}, "amount": {"1.000.000"}}
	tests := []struct {
		name       string
		form       url.Values
		err        error
		wantStatus int
		wantBody   string
		wantSent   string
	}{
		{name: "from a transaction", form: valid, wantStatus: http.StatusSeeOther, wantSent: "3 10 1000000"},
		{name: "by hand", form: url.Values{"fund_id": {"1"}, "transaction_id": {"manual"}, "amount": {"2000000"}, "deposited_on": {"2026-09-01"}, "note": {"tháng 9"}},
			wantStatus: http.StatusSeeOther, wantSent: "1 - 2000000 2026-09-01 tháng 9"},
		{name: "by hand without a date", form: url.Values{"fund_id": {"1"}, "transaction_id": {"manual"}, "amount": {"2000000"}},
			wantStatus: http.StatusBadRequest, wantBody: "Hãy chọn ngày nạp"},
		{name: "no fund", form: url.Values{"transaction_id": {"10"}, "amount": {"1"}}, wantStatus: http.StatusBadRequest, wantBody: "Hãy chọn nguồn"},
		{name: "amount not a number", form: url.Values{"fund_id": {"3"}, "transaction_id": {"10"}, "amount": {"một triệu"}},
			wantStatus: http.StatusBadRequest, wantBody: "Nhập số tiền bằng đồng"},
		{name: "more than the transaction holds", form: valid, err: service.ErrNoInvestPart, wantStatus: http.StatusBadRequest, wantBody: "Giao dịch này không còn đủ"},
		{name: "already in this fund", form: valid, err: service.ErrDepositExists, wantStatus: http.StatusConflict, wantBody: "đã được ghi vào nguồn này"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &webInvest{err: tt.err}
			w := httptest.NewRecorder()
			newInvestRouter(f).ServeHTTP(w, formRequest("/ui/investments/deposit", tt.form))
			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body:\n%s", w.Code, tt.wantStatus, w.Body)
			}
			if tt.wantStatus == http.StatusSeeOther {
				if loc := w.Header().Get("Location"); !strings.Contains(loc, "done=deposited") {
					t.Errorf("Location = %q, want done=deposited", loc)
				}
				if f.deposited != tt.wantSent {
					t.Errorf("sent %q, want %q", f.deposited, tt.wantSent)
				}
				return
			}
			body := w.Body.String()
			if !strings.Contains(body, tt.wantBody) {
				t.Errorf("body lacks %q", tt.wantBody)
			}
			if a := tt.form.Get("amount"); !strings.Contains(body, `value="`+a+`"`) {
				t.Errorf("the amount typed (%q) is lost after a mistake", a)
			}
		})
	}
}
