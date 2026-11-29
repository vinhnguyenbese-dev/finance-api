package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// webTx is a TransactionService fake for the web page: canned rows and
// categories, and it remembers what the forms sent.
type webTx struct {
	rows    []service.Transaction
	cats    []service.Category
	err     error
	created *service.CreateTransactionInput
	updated string
}

func (f *webTx) Create(_ context.Context, in service.CreateTransactionInput) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	f.created = &in
	return service.Transaction{ID: 9, OccurredAt: in.OccurredAt, Amount: in.Amount, Description: in.Description}, nil
}

func (f *webTx) ListByMonth(context.Context, time.Time) ([]service.Transaction, error) {
	return f.rows, nil
}

func (f *webTx) UpdateCategory(_ context.Context, id int64, code string) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	f.updated = code
	return service.Transaction{ID: id}, nil
}

func (f *webTx) Categories(context.Context) ([]service.Category, error) {
	return f.cats, nil
}

type webStats struct{ err error }

// Monthly has data only for the last month asked for, like a new user whose
// first statement is this month's.
func (f webStats) Monthly(_ context.Context, _, to time.Time) ([]service.MonthTotal, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []service.MonthTotal{{Month: to, Income: 15_000_000, Expense: 45_000}}, nil
}

func (f webStats) ByCategory(context.Context, time.Time) ([]service.CategoryTotal, error) {
	food := int64(1)
	return []service.CategoryTotal{{CategoryID: &food, Code: "food", Name: "Ăn uống", Expense: 45_000, Percent: 100}}, nil
}

type webImport struct{}

func (webImport) Import(_ context.Context, _ io.Reader, format string) (service.ImportResult, error) {
	if format != "csv" {
		return service.ImportResult{}, fmt.Errorf("%w: unsupported file format %q", service.ErrInvalidInput, format)
	}
	return service.ImportResult{Imported: 2, Skipped: 1, Errors: []service.RowError{{Line: 4, Message: "bad date"}}}, nil
}

func sampleWebTx() *webTx {
	food, ai, cp := int64(1), 62, "CIRCLE K"
	return &webTx{
		cats: []service.Category{{ID: 1, Code: "food", Name: "Ăn uống"}, {ID: 2, Code: "move", Name: "Di chuyển"}},
		rows: []service.Transaction{
			{ID: 1, OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), Amount: -45_000,
				Description: "CIRCLE K Q1", Counterparty: &cp, CategoryID: &food, AIConfidence: &ai},
			{ID: 2, OccurredAt: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), Amount: 15_000_000,
				Description: "<script>alert(1)</script>"},
		},
	}
}

func newWebRouter(tx *webTx, stats webStats) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewWebHandler(tx, stats, webImport{})
	h.now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	r := gin.New()
	r.Use(CrossOriginGuard())
	r.GET("/ui", h.Index)
	r.POST("/ui/transactions", h.Create)
	r.POST("/ui/transactions/:id/category", h.UpdateCategory)
	r.POST("/ui/imports", h.Import)
	return r
}

func formRequest(path string, values url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func uploadRequest(t *testing.T, filename, content string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	if err := w.WriteField("month", "2026-11"); err != nil {
		t.Fatal(err)
	}
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(part, content); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/ui/imports", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func TestWebHandler(t *testing.T) {
	validAdd := url.Values{"month": {"2026-11"}, "kind": {"expense"}, "occurred_at": {"2026-11-20"}, "amount": {"45.000"}, "description": {"Phở"}}

	tests := []struct {
		name         string
		svcErr       error
		statsErr     error
		req          func(t *testing.T) *http.Request
		wantStatus   int
		wantLocation string
		want         []string // all must appear in the body
		notWant      []string
		check        func(t *testing.T, tx *webTx)
	}{
		{
			name:       "month page",
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui?month=2026-11", nil) },
			wantStatus: http.StatusOK,
			want: []string{"Tháng 11/2026", `<html lang="vi">`, "CIRCLE K Q1", "−45.000 ₫", "+15.000.000 ₫",
				`<option value="food" selected>Ăn uống</option>`, "AI gợi ý, chắc 62%", "02/11", "100,0%"},
		},
		{
			name:       "income and spending chart",
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui?month=2026-11", nil) },
			wantStatus: http.StatusOK,
			want: []string{
				`aria-label="Tháng 11/2026: thu 15.000.000` + " " + `₫, chi 45.000` + " " + `₫"`,
				`aria-label="Tháng 6/2026: thu 0` + " " + `₫, chi 0` + " " + `₫"`,
				`class="month month--sel"`, `style="height: 100%"`, `<span>15tr</span>`, ">T6<", "Xem dạng bảng",
			},
		},
		{
			name:       "text from statements is escaped",
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui?month=2026-11", nil) },
			wantStatus: http.StatusOK,
			want:       []string{"&lt;script&gt;alert(1)&lt;/script&gt;"},
			notWant:    []string{"<script>alert(1)"},
		},
		{
			name:       "current month by default",
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui", nil) },
			wantStatus: http.StatusOK,
			want:       []string{"Tháng 11/2026", `href="/ui?month=2026-10"`, `href="/ui?month=2026-12"`},
		},
		{
			name:       "bad month",
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui?month=nov", nil) },
			wantStatus: http.StatusBadRequest,
			want:       []string{"Tháng phải có dạng 2026-11."},
		},
		{
			name: "success notice after redirect",
			req: func(*testing.T) *http.Request {
				return httptest.NewRequest(http.MethodGet, "/ui?month=2026-11&done=added", nil)
			},
			wantStatus: http.StatusOK,
			want:       []string{"Đã thêm giao dịch."},
		},
		{
			name:         "add expense",
			req:          func(*testing.T) *http.Request { return formRequest("/ui/transactions", validAdd) },
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui?done=added&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.created == nil || tx.created.Amount != -45_000 || tx.created.Source != "manual" || tx.created.Description != "Phở" {
					t.Errorf("created = %+v, want an expense of -45000 from manual", tx.created)
				}
			},
		},
		{
			name: "add income takes the sign from the kind",
			req: func(*testing.T) *http.Request {
				v := url.Values{"kind": {"income"}, "occurred_at": {"2026-11-01"}, "amount": {"-1.000.000"}, "description": {"Lương"}}
				return formRequest("/ui/transactions", v)
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui?done=added&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.created == nil || tx.created.Amount != 1_000_000 {
					t.Errorf("created = %+v, want amount 1000000", tx.created)
				}
			},
		},
		{
			name: "add with a bad amount keeps what was typed",
			req: func(*testing.T) *http.Request {
				v := url.Values{"month": {"2026-11"}, "kind": {"expense"}, "occurred_at": {"2026-11-20"}, "amount": {"abc"}, "description": {"Phở bò"}}
				return formRequest("/ui/transactions", v)
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Nhập số tiền bằng đồng", `id="amount-error"`, `aria-invalid="true"`, `value="Phở bò"`, `value="abc"`},
			check: func(t *testing.T, tx *webTx) {
				if tx.created != nil {
					t.Errorf("Create was called with %+v", tx.created)
				}
			},
		},
		{
			name:       "service error shows under its field",
			svcErr:     service.ErrInvalidDescription,
			req:        func(*testing.T) *http.Request { return formRequest("/ui/transactions", validAdd) },
			wantStatus: http.StatusBadRequest,
			want:       []string{`id="description-error"`, "Hãy nhập mô tả."},
			notWant:    []string{"description is required"},
		},
		{
			name:       "database error is hidden",
			svcErr:     errors.New("dial tcp: secret host"),
			req:        func(*testing.T) *http.Request { return formRequest("/ui/transactions", validAdd) },
			wantStatus: http.StatusInternalServerError,
			want:       []string{"Lỗi máy chủ, hãy thử lại sau."},
			notWant:    []string{"secret host"},
		},
		{
			name: "correct a category",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/1/category", url.Values{"month": {"2026-11"}, "category": {"move"}})
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui?done=corrected&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.updated != "move" {
					t.Errorf("updated = %q, want move", tx.updated)
				}
			},
		},
		{
			name:   "correct an unknown transaction",
			svcErr: service.ErrNotFound,
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/999/category", url.Values{"category": {"move"}})
			},
			wantStatus: http.StatusNotFound,
			want:       []string{"Không tìm thấy giao dịch này."},
		},
		{
			name: "correct with a bad id",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/abc/category", url.Values{"category": {"move"}})
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Mã giao dịch phải là số nguyên dương."},
		},
		{
			name:       "import shows the report",
			req:        func(t *testing.T) *http.Request { return uploadRequest(t, "statement.CSV", "a,b\n") },
			wantStatus: http.StatusOK,
			want:       []string{"Đã nhập 2 giao dịch, bỏ qua 1 giao dịch đã có.", "1 dòng không nhập được", "Dòng 4: bad date"},
		},
		{
			name:       "import of an unsupported file",
			req:        func(t *testing.T) *http.Request { return uploadRequest(t, "statement.pdf", "%PDF") },
			wantStatus: http.StatusBadRequest,
			want:       []string{"Chỉ nhận file .csv hoặc .xlsx."},
		},
		{
			name: "import without a file",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/imports", url.Values{"month": {"2026-11"}})
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Hãy chọn file sao kê (.csv hoặc .xlsx)."},
		},
		{
			name: "form posted from another site is rejected",
			req: func(*testing.T) *http.Request {
				req := formRequest("/ui/transactions", validAdd)
				req.Header.Set("Sec-Fetch-Site", "cross-site")
				return req
			},
			wantStatus: http.StatusForbidden,
			check: func(t *testing.T, tx *webTx) {
				if tx.created != nil {
					t.Errorf("Create ran for a cross-site post: %+v", tx.created)
				}
			},
		},
		{
			name:       "page still shows when loading fails",
			statsErr:   errors.New("dial tcp: secret host"),
			req:        func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, "/ui?month=2026-11", nil) },
			wantStatus: http.StatusInternalServerError,
			want:       []string{"Không tải được dữ liệu tháng 11/2026. Lỗi máy chủ, hãy thử lại sau."},
			notWant:    []string{"secret host"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := sampleWebTx()
			tx.err = tt.svcErr
			r := newWebRouter(tx, webStats{err: tt.statsErr})
			w := httptest.NewRecorder()

			r.ServeHTTP(w, tt.req(t))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			if got := w.Header().Get("Location"); got != tt.wantLocation {
				t.Errorf("Location = %q, want %q", got, tt.wantLocation)
			}
			for _, s := range tt.want {
				if !strings.Contains(w.Body.String(), s) {
					t.Errorf("body does not contain %q", s)
				}
			}
			for _, s := range tt.notWant {
				if strings.Contains(w.Body.String(), s) {
					t.Errorf("body contains %q", s)
				}
			}
			if tt.check != nil {
				tt.check(t, tx)
			}
		})
	}
}

func TestNewTrendChart(t *testing.T) {
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	totals := []service.MonthTotal{
		{Month: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), Income: 15_000_000, Expense: 3_000_000},
		{Month: nov, Income: 0, Expense: 1_037_000},
	}

	c := newTrendChart(totals, nov)

	if c.Empty || len(c.Months) != trendMonths {
		t.Fatalf("Empty = %v, %d months, want %d", c.Empty, len(c.Months), trendMonths)
	}
	if first := c.Months[0].Month; !first.Equal(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("first month = %v, want June 2026", first)
	}
	var labels []string
	for _, tk := range c.Ticks {
		labels = append(labels, tk.Label)
	}
	if got := strings.Join(labels, " "); got != "0 5tr 10tr 15tr" {
		t.Errorf("ticks = %q, want 0 5tr 10tr 15tr", got)
	}
	sep, last := c.Months[3], c.Months[5]
	if sep.IncomePct != 100 || sep.ExpensePct != 20 {
		t.Errorf("September bars = %v%% / %v%%, want 100 / 20", sep.IncomePct, sep.ExpensePct)
	}
	if !last.Selected || last.Expense != 1_037_000 || last.ExpensePct != 6.9 {
		t.Errorf("November = %+v, want selected, spending 1037000 at 6.9%%", last)
	}
	if c.Months[4].Income != 0 || c.Months[4].IncomePct != 0 {
		t.Errorf("October has no data but got %+v", c.Months[4])
	}

	if empty := newTrendChart(nil, nov); !empty.Empty || len(empty.Ticks) != 0 {
		t.Errorf("no data: %+v, want Empty and no ticks", empty)
	}
}

func TestNiceStepAndCompactVND(t *testing.T) {
	steps := []struct{ top, want int64 }{
		{15_000_000, 5_000_000},
		{1_037_000, 500_000},
		{9_000_000, 2_500_000},
		{7, 2},
	}
	for _, tt := range steps {
		if got := niceStep(tt.top, 4); got != tt.want {
			t.Errorf("niceStep(%d, 4) = %d, want %d", tt.top, got, tt.want)
		}
	}

	labels := []struct {
		in   int64
		want string
	}{
		{0, "0"}, {999, "999"}, {500_000, "500k"}, {1_500_000, "1,5tr"},
		{2_500_000, "2,5tr"}, {15_000_000, "15tr"}, {1_200_000_000, "1,2 tỷ"},
	}
	for _, tt := range labels {
		if got := compactVND(tt.in); got != tt.want {
			t.Errorf("compactVND(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestFormatVND(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 ₫"},
		{999, "999 ₫"},
		{1000, "1.000 ₫"},
		{-45_000, "−45.000 ₫"},
		{1_250_000, "1.250.000 ₫"},
		{math.MinInt64, "−9.223.372.036.854.775.808 ₫"},
	}
	for _, tt := range tests {
		if got := formatVND(tt.in); got != tt.want {
			t.Errorf("formatVND(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
