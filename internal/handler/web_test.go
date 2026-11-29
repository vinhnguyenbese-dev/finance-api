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
	note    string // note sent with the category picker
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

func (f *webTx) UpdateCategory(_ context.Context, id int64, code, note string) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	f.updated, f.note = code, note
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
	food, ai, cp, note := int64(1), 62, "CIRCLE K", "quà sinh nhật"
	return &webTx{
		cats: []service.Category{{ID: 1, Code: "food", Name: "Ăn uống"}, {ID: 2, Code: "move", Name: "Di chuyển"}},
		rows: []service.Transaction{
			{ID: 1, OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), Amount: -45_000,
				Description: "CIRCLE K Q1", Counterparty: &cp, CategoryID: &food, AIConfidence: &ai},
			{ID: 2, OccurredAt: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), Amount: 15_000_000,
				Description: "<script>alert(1)</script>", Note: &note},
		},
	}
}

func newWebRouter(tx *webTx, stats webStats) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewWebHandler(tx, stats, webImport{})
	h.now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	r := gin.New()
	r.Use(CrossOriginGuard())
	r.GET("/ui", h.Overview)
	r.GET("/ui/transactions", h.Transactions)
	r.GET("/ui/import", h.ImportPage)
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

func get(path string) func(*testing.T) *http.Request {
	return func(*testing.T) *http.Request { return httptest.NewRequest(http.MethodGet, path, nil) }
}

// current is how the sidebar marks the link of the page shown.
func current(path string) string {
	return `href="` + path + `" aria-current="page"`
}

const nbsp = string(rune(0xa0)) // between an amount and ₫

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
		// Overview
		{
			name:       "overview",
			req:        get("/ui?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{"<title>Tổng quan tháng 11/2026 | finance-api</title>", `<html lang="vi">`, "Tháng 11/2026",
				current("/ui?month=2026-11"), `href="/ui/transactions?month=2026-11"`, "2 giao dịch trong tháng",
				"15.000.000" + nbsp + "₫", "100,0%", `href="/ui/transactions?month=2026-11&category=food"`},
			notWant: []string{"CIRCLE K Q1", `action="/ui/transactions"`},
		},
		{
			name:       "income and spending chart",
			req:        get("/ui?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{
				`aria-label="Tháng 11/2026: thu 15.000.000` + nbsp + `₫, chi 45.000` + nbsp + `₫"`,
				`aria-label="Tháng 6/2026: thu 0` + nbsp + `₫, chi 0` + nbsp + `₫"`,
				`class="month month--sel"`, `style="height: 100%"`, `<span>15tr</span>`, ">T6<", "Xem dạng bảng",
			},
		},
		{
			name:       "current month by default",
			req:        get("/ui"),
			wantStatus: http.StatusOK,
			want:       []string{"Tháng 11/2026", `href="/ui?month=2026-10"`, `href="/ui?month=2026-12"`},
		},
		{
			name:       "bad month",
			req:        get("/ui?month=nov"),
			wantStatus: http.StatusBadRequest,
			want:       []string{"Tháng phải có dạng 2026-11."},
		},
		{
			name:       "page still shows when loading fails",
			statsErr:   errors.New("dial tcp: secret host"),
			req:        get("/ui?month=2026-11"),
			wantStatus: http.StatusInternalServerError,
			want:       []string{"Không tải được dữ liệu tháng 11/2026. Lỗi máy chủ, hãy thử lại sau."},
			notWant:    []string{"secret host"},
		},

		// Transactions
		{
			name:       "transactions",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{"<title>Giao dịch tháng 11/2026 | finance-api</title>", "Giao dịch tháng 11/2026",
				current("/ui/transactions?month=2026-11"), "<span>2 giao dịch</span>",
				"CIRCLE K Q1", "−45.000" + nbsp + "₫", "+15.000.000" + nbsp + "₫",
				`<option value="food" selected>Ăn uống</option>`, "AI gợi ý, chắc 62%", "02/11", `<option value="none">Chưa phân loại</option>`},
			notWant: []string{`name="filter"`},
		},
		{
			name:       "text from statements is escaped",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want:       []string{"&lt;script&gt;alert(1)&lt;/script&gt;"},
			notWant:    []string{"<script>alert(1)"},
		},
		{
			name:       "transactions of one category",
			req:        get("/ui/transactions?month=2026-11&category=food"),
			wantStatus: http.StatusOK,
			want: []string{"CIRCLE K Q1", "<span>1 giao dịch</span>", `<input type="hidden" name="filter" value="food">`,
				`href="/ui/transactions?month=2026-10&category=food"`, `href="/ui/transactions?month=2026-12&category=food"`},
			notWant: []string{"alert(1)"},
		},
		{
			name:       "uncategorized transactions",
			req:        get("/ui/transactions?month=2026-11&category=none"),
			wantStatus: http.StatusOK,
			want:       []string{"alert(1)", `<option value="none" selected>Chưa phân loại</option>`},
			notWant:    []string{"CIRCLE K Q1"},
		},
		{
			name:       "unknown category filter",
			req:        get("/ui/transactions?month=2026-11&category=xyz"),
			wantStatus: http.StatusBadRequest,
			want:       []string{"Không có danh mục này.", "CIRCLE K Q1", "alert(1)"},
		},
		{
			name:       "success notice after redirect",
			req:        get("/ui/transactions?month=2026-11&done=added"),
			wantStatus: http.StatusOK,
			want:       []string{"Đã thêm giao dịch."},
		},

		// Import page and the add form
		{
			name:       "import page",
			req:        get("/ui/import?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{"<title>Nhập dữ liệu | finance-api</title>", current("/ui/import?month=2026-11"),
				`action="/ui/imports"`, `action="/ui/transactions"`, `<option value="">Để app tự phân loại</option>`,
				"<dt><code>fd</code></dt><dd>Ăn uống</dd>", "<dt><code>mv</code></dt><dd>Di chuyển</dd>",
				"<dt><code>bl</code></dt><dd>bill</dd>"},
		},
		{
			name:         "add expense",
			req:          func(*testing.T) *http.Request { return formRequest("/ui/transactions", validAdd) },
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=added&month=2026-11",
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
			wantLocation: "/ui/transactions?done=added&month=2026-11",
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
			want: []string{current("/ui/import?month=2026-11"), "Nhập số tiền bằng đồng",
				`id="amount-error"`, `aria-invalid="true"`, `value="Phở bò"`, `value="abc"`},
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
			name: "add with a note",
			req: func(*testing.T) *http.Request {
				v := url.Values{"kind": {"expense"}, "occurred_at": {"2026-11-20"}, "amount": {"500.000"}, "description": {"CK"}, "category": {"food"}, "note": {"ăn trưa với khách"}}
				return formRequest("/ui/transactions", v)
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=added&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.created == nil || tx.created.CategoryCode != "food" || tx.created.Note != "ăn trưa với khách" {
					t.Errorf("created = %+v, want food with its note", tx.created)
				}
			},
		},
		{
			name:   "too long a note shows under its field",
			svcErr: service.ErrInvalidNote,
			req: func(*testing.T) *http.Request {
				v := url.Values{"kind": {"expense"}, "occurred_at": {"2026-11-20"}, "amount": {"500.000"}, "description": {"CK"}, "category": {"other"}, "note": {"x"}}
				return formRequest("/ui/transactions", v)
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{`id="note-error"`, "Ghi chú dài tối đa 255 ký tự.", `value="x"`},
		},

		// Category picker
		{
			name:       "every row has a note field, prefilled, and keeps the full description in a title",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{`title="CIRCLE K Q1"`, `id="note-2" name="note" maxlength="255" autocomplete="off" placeholder="Ghi chú: chi vào việc gì" value="quà sinh nhật" form="row-2"`,
				`id="note-1" name="note" maxlength="255" autocomplete="off" placeholder="Ghi chú: chi vào việc gì" value="" form="row-1"`},
		},
		{
			name:       "the row's fields join the form in the Action column",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{`<th scope="col">Mô tả</th><th scope="col" class="r">Số tiền</th><th scope="col">Danh mục</th><th scope="col">Ghi chú</th><th scope="col">Action</th></tr>`,
				`<select id="cat-1" name="category" required form="row-1">`,
				`<form id="row-1" method="post" action="/ui/transactions/1/category">`},
		},
		{
			name: "save a note with the category",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/2/category", url.Values{"month": {"2026-11"}, "category": {"move"}, "note": {"học phí"}})
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=corrected&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.updated != "move" || tx.note != "học phí" {
					t.Errorf("updated = %q with note %q, want move with học phí", tx.updated, tx.note)
				}
			},
		},
		{
			name: "correct a category",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/1/category", url.Values{"month": {"2026-11"}, "category": {"move"}})
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=corrected&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if tx.updated != "move" {
					t.Errorf("updated = %q, want move", tx.updated)
				}
			},
		},
		{
			name: "correct a category goes back to the filtered list",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/1/category", url.Values{"month": {"2026-11"}, "category": {"move"}, "filter": {"food"}})
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?category=food&done=corrected&month=2026-11",
		},
		{
			name:   "correct an unknown transaction",
			svcErr: service.ErrNotFound,
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/999/category", url.Values{"category": {"move"}})
			},
			wantStatus: http.StatusNotFound,
			want:       []string{"Không tìm thấy giao dịch này.", current("/ui/transactions?month=2026-11")},
		},
		{
			name: "correct with a bad id",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/abc/category", url.Values{"category": {"move"}})
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Mã giao dịch phải là số nguyên dương."},
		},

		// Statement upload
		{
			name:       "import shows the report",
			req:        func(t *testing.T) *http.Request { return uploadRequest(t, "statement.CSV", "a,b\n") },
			wantStatus: http.StatusOK,
			want: []string{current("/ui/import?month=2026-11"),
				"Đã nhập 2 giao dịch, bỏ qua 1 giao dịch đã có.", "1 dòng không nhập được", "Dòng 4: bad date"},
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
