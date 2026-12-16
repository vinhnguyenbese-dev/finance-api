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
	saved   []string // one "id code note" per row saved, in order
	deleted []int64
	split   []string // one "id parts" per split saved, in order
	failIDs map[int64]error
}

func (f *webTx) Delete(_ context.Context, id int64) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = append(f.deleted, id)
	return nil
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
	if err := f.failIDs[id]; err != nil {
		return service.Transaction{}, err
	}
	f.saved = append(f.saved, fmt.Sprintf("%d %s %s", id, code, note))
	return service.Transaction{ID: id}, nil
}

func (f *webTx) Categories(context.Context) ([]service.Category, error) {
	return f.cats, nil
}

func (f *webTx) Split(_ context.Context, id int64, parts []service.SplitInput) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	f.split = append(f.split, fmt.Sprintf("%d %v", id, parts))
	return service.Transaction{ID: id}, nil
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
	return []service.CategoryTotal{{CategoryID: &food, Code: "food", Name: "Ăn uống", Amount: 45_000, Percent: 100}}, nil
}

// IncomeByCategory: the salary and an uncategorized transfer in.
func (f webStats) IncomeByCategory(context.Context, time.Time) ([]service.CategoryTotal, error) {
	salary := int64(7)
	return []service.CategoryTotal{
		{CategoryID: &salary, Code: "salary", Name: "Lương", Amount: 12_000_000, Percent: 80},
		{Name: "Chưa phân loại", Amount: 3_000_000, Percent: 20},
	}, nil
}

// IncomeSplit: 9tr of needs out of 15tr income, 60%, above the 50% limit.
func (f webStats) IncomeSplit(context.Context, time.Time) (service.IncomeSplit, error) {
	if f.err != nil {
		return service.IncomeSplit{}, f.err
	}
	return service.SplitIncome(15_000_000, []service.CategoryTotal{{Code: "food", Group: service.GroupNeed, Amount: 9_000_000}}), nil
}

type webImport struct{}

func (webImport) Import(_ context.Context, _ io.Reader, format string) (service.ImportResult, error) {
	if format != "csv" {
		return service.ImportResult{}, fmt.Errorf("%w: unsupported file format %q", service.ErrInvalidInput, format)
	}
	return service.ImportResult{Imported: 2, Skipped: 1, Errors: []service.RowError{{Line: 4, Message: "bad date"}}}, nil
}

func sampleWebTx() *webTx {
	food, cp, note := int64(1), "CIRCLE K", "quà sinh nhật"
	return &webTx{
		cats: []service.Category{{ID: 1, Code: "food", Name: "Ăn uống"}, {ID: 2, Code: "move", Name: "Di chuyển"}},
		rows: []service.Transaction{
			{ID: 1, OccurredAt: time.Date(2026, 11, 2, 0, 0, 0, 0, time.UTC), Amount: -45_000,
				Description: "CIRCLE K Q1", Counterparty: &cp, CategoryID: &food},
			{ID: 2, OccurredAt: time.Date(2026, 11, 5, 0, 0, 0, 0, time.UTC), Amount: 15_000_000,
				Description: "<script>alert(1)</script>", Note: &note},
		},
	}
}

func newWebRouter(tx *webTx, stats webStats) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewWebHandler(tx, stats, webImport{}, &webDebts{}, &webInvest{})
	h.now = func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }
	r := gin.New()
	r.Use(CrossOriginGuard())
	r.GET("/ui", h.Overview)
	r.GET("/ui/transactions", h.Transactions)
	r.GET("/ui/import", h.ImportPage)
	r.POST("/ui/transactions", h.Create)
	r.POST("/ui/transactions/save", h.SaveRows)
	r.POST("/ui/transactions/:id/delete", h.DeleteRow)
	r.POST("/ui/transactions/:id/split", h.SplitRow)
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

	// table is what the transactions form sends when nothing was changed,
	// with extra on top: row 1 in food without a note, row 2 uncategorized
	// (its disabled option sends no category) with a note.
	table := func(extra url.Values) url.Values {
		v := url.Values{"month": {"2026-11"}, "id": {"1", "2"},
			"category-1": {"food"}, "orig-category-1": {"food"}, "note-1": {""}, "orig-note-1": {""},
			"orig-category-2": {""}, "note-2": {"quà sinh nhật"}, "orig-note-2": {"quà sinh nhật"}}
		for k, vs := range extra {
			v[k] = vs
		}
		return v
	}

	tests := []struct {
		name         string
		svcErr       error
		failIDs      map[int64]error // UpdateCategory fails for these rows only
		statsErr     error
		req          func(t *testing.T) *http.Request
		wantStatus   int
		wantLocation string
		want         []string // all must appear in the body
		notWant      []string
		wantSaved    string // rows saved, "id code note" joined by "|"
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
			name:       "income and spending by category",
			req:        get("/ui?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{
				`<h2 id="income-title">Thu theo danh mục</h2>`, `<ol class="card cats cats--in">`,
				`href="/ui/transactions?month=2026-11&category=salary" aria-label="Lương: thu 12.000.000` + nbsp + `₫, 80,0%. Xem giao dịch"`,
				`href="/ui/transactions?month=2026-11&category=none" aria-label="Chưa phân loại: thu 3.000.000` + nbsp + `₫, 20,0%. Xem giao dịch"`,
				`style="width: 25%"`, // 3tr against the largest, 12tr
				`<h2 id="cat-title">Chi theo danh mục</h2>`, `<ol class="card cats">`,
				`aria-label="Ăn uống: chi 45.000` + nbsp + `₫, 100,0%. Xem giao dịch"`,
			},
		},
		{
			name:       "share of income",
			req:        get("/ui?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{
				`<h2 id="share-title">Tỷ lệ trên tổng thu</h2>`,
				`<span class="sr-only">Thiết yếu: 9.000.000` + nbsp + `₫, 60,0% tổng thu, tối đa 50,0%, vượt mức</span>`,
				`style="width: 60%"`, `style="left: 50%"`, // the bar and the limit tick
				`<span class="sr-only">Chênh lệch: 6.000.000` + nbsp + `₫, 40,0% tổng thu</span>`,
				`<span class="sr-only">Tiết kiệm, đầu tư: 0` + nbsp + `₫, 0,0% tổng thu, tối thiểu 20,0% cùng trả nợ, chưa đạt</span>`,
				`<span class="sr-only">Trả nợ: 0` + nbsp + `₫, 0,0% tổng thu</span>`,
				"tối thiểu 20,0% cùng trả nợ <b>chưa đạt</b>",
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
				`<option value="food" selected>Ăn uống</option>`, "02/11", `<option value="none">Chưa phân loại</option>`},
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

		// The transactions table: one form, saved one row or all changed rows
		{
			name:       "every row has a note field, prefilled, and keeps the full description in a title",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{`title="CIRCLE K Q1"`, `id="note-2" name="note-2" maxlength="255" autocomplete="off" placeholder="Ghi chú: chi vào việc gì" value="quà sinh nhật" form="bulk"`,
				`id="note-1" name="note-1" maxlength="255" autocomplete="off" placeholder="Ghi chú: chi vào việc gì" value="" form="bulk"`},
		},
		{
			name:       "the table is one form with a save-all button",
			req:        get("/ui/transactions?month=2026-11"),
			wantStatus: http.StatusOK,
			want: []string{`<main class="page page--transactions"`,
				`<th scope="col">Mô tả</th><th scope="col" class="r">Số tiền</th><th scope="col">Danh mục</th><th scope="col">Ghi chú</th><th scope="col">Action</th></tr>`,
				`<form id="bulk" class="tx-bar" method="post" action="/ui/transactions/save">`, "Lưu tất cả</button>",
				`<select id="cat-1" name="category-1" form="bulk">`, `<input type="hidden" name="id" value="1" form="bulk">`,
				`<input type="hidden" name="orig-category-1" value="food" form="bulk">`, `<input type="hidden" name="orig-note-2" value="quà sinh nhật" form="bulk">`,
				`form="bulk" name="only" value="1">Lưu</button>`},
		},
		{
			// Xoá only opens a popover; its own form, inside the popover,
			// deletes. The popup names the row so the right one goes.
			name:       "Xoá opens a confirmation popup",
			req:        get("/ui/transactions?month=2026-11&category=food"),
			wantStatus: http.StatusOK,
			want: []string{`type="button" popovertarget="del-1">Xoá</button>`,
				`<div id="del-1" class="confirm" popover role="dialog" aria-labelledby="del-1-title">`,
				`<p id="del-1-title" class="confirm__title">Xoá giao dịch này?</p>`, "CIRCLE K Q1", `<p class="confirm__amt num">−45.000` + nbsp + "₫</p>",
				`<form method="post" action="/ui/transactions/1/delete"`, `<input type="hidden" name="month" value="2026-11">`,
				`<input type="hidden" name="filter" value="food">`,
				`popovertarget="del-1" popovertargetaction="hide" autofocus>Huỷ</button>`},
		},
		{
			name: "Xoá in the popup deletes and goes back to the filtered list",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/2/delete", url.Values{"month": {"2026-11"}, "filter": {"food"}})
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?category=food&done=deleted&month=2026-11",
			check: func(t *testing.T, tx *webTx) {
				if len(tx.deleted) != 1 || tx.deleted[0] != 2 {
					t.Errorf("deleted = %v, want [2]", tx.deleted)
				}
			},
		},
		{
			name:       "deleted notice after redirect",
			req:        get("/ui/transactions?month=2026-11&done=deleted"),
			wantStatus: http.StatusOK,
			want:       []string{"Đã xoá giao dịch."},
		},
		{
			name:   "Xoá on a row that is already gone",
			svcErr: service.ErrNotFound,
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/1/delete", url.Values{"month": {"2026-11"}})
			},
			wantStatus: http.StatusNotFound,
			want:       []string{"Không tìm thấy giao dịch này.", current("/ui/transactions?month=2026-11")},
		},
		{
			name: "Xoá with a bad id",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/abc/delete", url.Values{"month": {"2026-11"}})
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Mã giao dịch phải là số nguyên dương."},
			check: func(t *testing.T, tx *webTx) {
				if len(tx.deleted) != 0 {
					t.Errorf("deleted = %v, want nothing", tx.deleted)
				}
			},
		},
		{
			name:       "saved notice after redirect",
			req:        get("/ui/transactions?month=2026-11&done=saved"),
			wantStatus: http.StatusOK,
			want:       []string{"Đã lưu các dòng đã sửa."},
		},
		{
			name: "Lưu on a row saves only that row",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"only": {"2"}, "category-2": {"move"}, "note-2": {"học phí"}}))
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=corrected&month=2026-11",
			wantSaved:    "2 move học phí",
		},
		{
			name: "Lưu on a row goes back to the filtered list",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"only": {"1"}, "filter": {"food"}}))
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?category=food&done=corrected&month=2026-11",
			wantSaved:    "1 food ",
		},
		{
			name: "Lưu on a row that has no category yet",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"only": {"2"}}))
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Hãy chọn danh mục trước khi lưu."},
		},
		{
			name:   "Lưu on an unknown row",
			svcErr: service.ErrNotFound,
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"only": {"1"}}))
			},
			wantStatus: http.StatusNotFound,
			want:       []string{"Không tìm thấy giao dịch này.", current("/ui/transactions?month=2026-11")},
		},
		{
			name: "Lưu with a bad id",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"only": {"abc"}}))
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Mã giao dịch phải là số nguyên dương."},
		},
		{
			name: "Lưu tất cả saves only the rows that changed",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"category-1": {"move"}, "note-1": {"ăn trưa"}}))
			},
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=saved&month=2026-11",
			wantSaved:    "1 move ăn trưa",
		},
		{
			name:         "Lưu tất cả with nothing changed",
			req:          func(*testing.T) *http.Request { return formRequest("/ui/transactions/save", table(nil)) },
			wantStatus:   http.StatusSeeOther,
			wantLocation: "/ui/transactions?done=nochange&month=2026-11",
		},
		{
			name:    "Lưu tất cả lists the rows it could not save and keeps the others",
			failIDs: map[int64]error{1: service.ErrUnknownCategory},
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"category-1": {"move"}, "category-2": {"move"}}))
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Đã lưu 1 dòng, 1 dòng chưa lưu được:", "<li>02/11 CIRCLE K Q1: Không có danh mục này.</li>"},
			wantSaved:  "2 move quà sinh nhật",
		},
		{
			name: "Lưu tất cả with a changed row that has no category",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"note-2": {"học phí"}}))
			},
			wantStatus: http.StatusBadRequest,
			want:       []string{"Đã lưu 0 dòng, 1 dòng chưa lưu được:", "<li>05/11 &lt;script&gt;alert(1)&lt;/script&gt;: Hãy chọn danh mục trước khi lưu.</li>"},
		},
		{
			name: "Lưu tất cả with a bad id saves nothing",
			req: func(*testing.T) *http.Request {
				return formRequest("/ui/transactions/save", table(url.Values{"id": {"1", "abc"}, "category-1": {"move"}}))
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
			tx.err, tx.failIDs = tt.svcErr, tt.failIDs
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
			if got := strings.Join(tx.saved, "|"); got != tt.wantSaved {
				t.Errorf("saved = %q, want %q", got, tt.wantSaved)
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

// Internal transfers are listed on the transactions page but left out of
// its totals, like in the reports, unless they are the category asked for.
func TestTransactionsTotalsLeaveOutInternal(t *testing.T) {
	food, internal := int64(1), int64(3)
	day := time.Date(2026, 11, 10, 0, 0, 0, 0, time.UTC)
	tx := &webTx{
		cats: []service.Category{{ID: 1, Code: "food", Name: "Ăn uống"}, {ID: 3, Code: "internal", Name: "Chuyển nội bộ"}},
		rows: []service.Transaction{
			{ID: 1, OccurredAt: day, Amount: -45_000, Description: "CIRCLE K", CategoryID: &food},
			{ID: 2, OccurredAt: day, Amount: -100_000, Description: "nb nap vi", CategoryID: &internal},
			{ID: 3, OccurredAt: day, Amount: 100_000, Description: "nb rut vi", CategoryID: &internal},
			{ID: 4, OccurredAt: day, Amount: 200_000, Description: "uncategorized income"},
		},
	}
	sum := func(label string, amount string) string {
		return label + ` <span class="num">` + amount + nbsp + "₫</span>"
	}

	tests := []struct {
		path          string
		want, notWant []string
	}{
		{
			path:    "/ui/transactions?month=2026-11",
			want:    []string{"<span>4 giao dịch</span>", sum("Thu", "200.000"), sum("Chi", "45.000"), "Không tính 2 khoản chuyển nội bộ", "nb nap vi"},
			notWant: []string{sum("Thu", "300.000"), sum("Chi", "145.000")},
		},
		{
			path:    "/ui/transactions?month=2026-11&category=internal",
			want:    []string{"<span>2 giao dịch</span>", sum("Thu", "100.000"), sum("Chi", "100.000")},
			notWant: []string{"Không tính"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			newWebRouter(tx, webStats{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", w.Code, w.Body)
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
		})
	}
}

func TestSplitRow(t *testing.T) {
	tests := []struct {
		name       string
		form       url.Values
		wantStatus int
		wantSplit  []string // what the service got
		wantText   string   // in the Location header (303) or the page (400)
	}{
		{
			name: "sends the filled rows",
			form: url.Values{"month": {"2026-11"}, "filter": {"transfer"},
				"part-category": {"debt", ""}, "part-amount": {"1.000.000", ""}, "part-note": {" tra no ", ""}},
			wantStatus: http.StatusSeeOther,
			wantSplit:  []string{"7 [{debt 1000000  tra no }]"},
			wantText:   "/ui/transactions?category=transfer&done=split&month=2026-11",
		},
		{
			name:       "all rows empty clears the split",
			form:       url.Values{"month": {"2026-11"}, "part-category": {"", ""}, "part-amount": {"", ""}},
			wantStatus: http.StatusSeeOther,
			wantSplit:  []string{"7 []"},
			wantText:   "done=split",
		},
		{
			name: "Bỏ tách clears whatever the rows hold",
			form: url.Values{"month": {"2026-11"}, "clear": {"1"},
				"part-category": {"debt", "shop"}, "part-amount": {"", "250.000"}},
			wantStatus: http.StatusSeeOther,
			wantSplit:  []string{"7 []"},
			wantText:   "done=split",
		},
		{
			name:       "category without amount",
			form:       url.Values{"month": {"2026-11"}, "part-category": {"debt"}, "part-amount": {""}},
			wantStatus: http.StatusBadRequest,
			wantText:   "Mỗi phần cần cả danh mục và số tiền.",
		},
		{
			name:       "amount without category",
			form:       url.Values{"month": {"2026-11"}, "part-category": {""}, "part-amount": {"500000"}},
			wantStatus: http.StatusBadRequest,
			wantText:   "Mỗi phần cần cả danh mục và số tiền.",
		},
		{
			name: "note without category and amount",
			form: url.Values{"month": {"2026-11"}, "part-category": {""}, "part-amount": {""},
				"part-note": {"tra no"}},
			wantStatus: http.StatusBadRequest,
			wantText:   "Mỗi phần cần cả danh mục và số tiền.",
		},
		{
			name:       "amount that is not a number",
			form:       url.Values{"month": {"2026-11"}, "part-category": {"debt"}, "part-amount": {"một triệu"}},
			wantStatus: http.StatusBadRequest,
			wantText:   "Nhập số tiền bằng đồng, ví dụ 45.000.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tx := &webTx{}
			w := httptest.NewRecorder()
			newWebRouter(tx, webStats{}).ServeHTTP(w, formRequest("/ui/transactions/7/split", tt.form))

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			if fmt.Sprint(tx.split) != fmt.Sprint(tt.wantSplit) {
				t.Errorf("service got %v, want %v", tx.split, tt.wantSplit)
			}
			got := w.Header().Get("Location")
			if tt.wantStatus != http.StatusSeeOther {
				got = w.Body.String()
			}
			if !strings.Contains(got, tt.wantText) {
				t.Errorf("answer %q does not contain %q", got, tt.wantText)
			}
		})
	}
}

func TestSplitRowInvalidSplit(t *testing.T) {
	tx := &webTx{err: service.ErrInvalidSplit}
	w := httptest.NewRecorder()
	form := url.Values{"month": {"2026-11"}, "part-category": {"debt"}, "part-amount": {"9.000.000"}}
	newWebRouter(tx, webStats{}).ServeHTTP(w, formRequest("/ui/transactions/7/split", form))

	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "tổng các phần phải nhỏ hơn số tiền giao dịch") {
		t.Errorf("status %d body %s, want 400 with the split message", w.Code, w.Body)
	}
}

// A split row counts per line: the part left in its own category and each
// part split off, so a filter finds the row through a part and its totals add
// only the lines that match.
func TestTransactionsSplitLines(t *testing.T) {
	transfer, debt, food, internal := int64(9), int64(11), int64(1), int64(3)
	debtNote := "tra no thang 11"
	day := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)
	tx := &webTx{
		cats: []service.Category{
			{ID: 1, Code: "food", Name: "Ăn uống"}, {ID: 3, Code: "internal", Name: "Chuyển nội bộ"},
			{ID: 9, Code: "transfer", Name: "Chuyển tiền"}, {ID: 11, Code: "debt", Name: "Nợ"},
		},
		rows: []service.Transaction{
			{ID: 1, OccurredAt: day, Amount: -3_000_000, Description: "CK cho me", CategoryID: &transfer,
				Splits: []service.Split{{CategoryID: &debt, Amount: -1_000_000, Note: &debtNote}}},
			{ID: 2, OccurredAt: day, Amount: -45_000, Description: "CIRCLE K", CategoryID: &food},
			{ID: 3, OccurredAt: day, Amount: -500_000, Description: "an va nap vi", CategoryID: &food,
				Splits: []service.Split{{CategoryID: &internal, Amount: -200_000}}},
		},
	}
	sum := func(label string, amount string) string {
		return label + ` <span class="num">` + amount + nbsp + "₫</span>"
	}

	tests := []struct {
		path          string
		want, notWant []string
	}{
		{
			path: "/ui/transactions?month=2026-11",
			want: []string{"<span>3 giao dịch</span>", sum("Chi", "3.345.000"), "Không tính 1 khoản chuyển nội bộ",
				`action="/ui/transactions/1/split"`, `<option value="debt" selected>Nợ</option>`, `value="1.000.000"`,
				`placeholder="Ghi chú (không bắt buộc)" value="tra no thang 11"`, `<span class="tx__part-note">tra no thang 11</span>`},
		},
		{
			path:    "/ui/transactions?month=2026-11&category=debt",
			want:    []string{"<span>1 giao dịch</span>", sum("Chi", "1.000.000"), "CK cho me"},
			notWant: []string{"CIRCLE K"},
		},
		{
			path: "/ui/transactions?month=2026-11&category=transfer",
			want: []string{"<span>1 giao dịch</span>", sum("Chi", "2.000.000")},
		},
		{
			path:    "/ui/transactions?month=2026-11&category=internal",
			want:    []string{"<span>1 giao dịch</span>", sum("Chi", "200.000"), "an va nap vi"},
			notWant: []string{"Không tính"},
		},
		{
			path: "/ui/transactions?month=2026-11&category=food",
			want: []string{"<span>2 giao dịch</span>", sum("Chi", "345.000")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			newWebRouter(tx, webStats{}).ServeHTTP(w, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if w.Code != http.StatusOK {
				t.Fatalf("status = %d, body %s", w.Code, w.Body)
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
		})
	}
}
