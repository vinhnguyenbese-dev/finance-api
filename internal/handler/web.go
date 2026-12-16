package handler

import (
	"bytes"
	"context"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/categorizer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/importer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// The web pages, each with its own link in the sidebar.
const (
	pageOverview     = "overview"     // totals and charts of a month
	pageTransactions = "transactions" // the month's transactions, by category
	pageImport       = "import"       // statement upload and the add form
	pageDebts        = "debts"        // money borrowed, by lender, and its repayments
	pageInvestments  = "investments"  // money invested, by fund
	pageLogin        = "login"        // sign in; the only page without the sidebar
)

// pagePaths are the pages' GET URLs: the sidebar links, the month picker's
// action and where a form redirects to.
var pagePaths = map[string]string{
	pageOverview:     "/ui",
	pageTransactions: "/ui/transactions",
	pageImport:       "/ui/import",
	pageDebts:        "/ui/debts",
	pageInvestments:  "/ui/investments",
	pageLogin:        "/ui/login",
}

// filterNone is the transactions page's filter for uncategorized rows.
const filterNone = "none"

//go:embed templates/*.html
var templateFS embed.FS

// pageTemplates holds one template per page: the shared layout.html (sidebar,
// month picker, banner) plus the page's file, which defines "title" and
// "content". They are parsed once when the program starts: a broken template
// stops it right away instead of failing on the first request. The files are
// embedded in the binary, so the Docker image needs nothing extra.
var pageTemplates = parsePages()

func parsePages() map[string]*template.Template {
	layout := template.Must(template.New("layout.html").Funcs(template.FuncMap{
		"vnd":      formatVND,
		"monthOf":  monthTitle,
		"monthIn":  monthInText,
		"monShort": func(t time.Time) string { return "T" + strconv.Itoa(int(t.Month())) },
		"day":      func(t time.Time) string { return t.Format("02/01") },
		"date":     func(t time.Time) string { return t.Format("02/01/2006") },
		// share is part as a whole percent of whole, for a bar's width.
		"share": func(part, whole int64) int64 {
			if whole <= 0 {
				return 0
			}
			return part * 100 / whole
		},
		"pct": func(p float64) string {
			return strings.Replace(strconv.FormatFloat(p, 'f', 1, 64), ".", ",", 1) + "%"
		},
	}).ParseFS(templateFS, "templates/layout.html"))

	pages := make(map[string]*template.Template, len(pagePaths))
	for page := range pagePaths {
		pages[page] = template.Must(template.Must(layout.Clone()).ParseFS(templateFS, "templates/"+page+".html"))
	}
	return pages
}

// The page is in Vietnamese. Go's time package only knows English month
// names, so months are written as numbers: "Tháng 11/2026".

// monthTitle starts a heading or a label: "Tháng 11/2026".
func monthTitle(t time.Time) string { return "Tháng " + t.Format("1/2006") }

// monthInText goes inside a sentence: "trong tháng 11/2026".
func monthInText(t time.Time) string { return "tháng " + t.Format("1/2006") }

// doneNotices are the messages shown after a successful form. The redirect
// URL carries only the key, so nothing the user typed ends up in the URL.
var doneNotices = map[string]string{
	"added":      "Đã thêm giao dịch.",
	"corrected":  "Đã lưu danh mục. Giao dịch mới từ cùng bên nhận hoặc gửi cũng sẽ được xếp vào danh mục này.",
	"saved":      "Đã lưu các dòng đã sửa. Giao dịch mới từ cùng bên nhận hoặc gửi cũng sẽ theo danh mục bạn chọn.",
	"nochange":   "Không có dòng nào thay đổi để lưu.",
	"deleted":    "Đã xoá giao dịch.",
	"split":      "Đã lưu cách tách giao dịch.",
	"debt-added": "Đã ghi khoản vay.",
	"debt-paid":  "Đã ghi khoản trả nợ.",
	"fund-added": "Đã tạo nguồn đầu tư.",
	"deposited":  "Đã ghi khoản nạp.",
}

// msgBadID answers a row form whose transaction id is not a positive integer.
const msgBadID = "Mã giao dịch phải là số nguyên dương."

// errPickCategory: a row of the transactions table was saved without a
// category (it is still "Chưa phân loại"). Saving needs one.
var errPickCategory = errors.New("pick a category before saving")

// Errors of the split form: a row with only a category or only an amount,
// and an amount that is not a number.
var (
	errSplitRow    = errors.New("a split part needs a category and an amount")
	errSplitAmount = errors.New("a split amount is not a number")
)

// emptySplitRows is how many blank rows the split popup adds after the
// existing parts, as long as MaxSplits allows.
const emptySplitRows = 2

// webMessage is the Vietnamese text the page shows for a service error. The
// JSON API keeps the English err.Error(); the status still comes from
// errorStatus, which also logs the unknown errors.
func webMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return "Không tìm thấy giao dịch này."
	case errors.Is(err, service.ErrDuplicate):
		return "Giao dịch này đã có rồi."
	case errors.Is(err, service.ErrInvalidAmount):
		return "Số tiền phải khác 0."
	case errors.Is(err, service.ErrInvalidDate):
		return "Hãy chọn ngày giao dịch."
	case errors.Is(err, service.ErrInvalidDescription):
		return "Hãy nhập mô tả."
	case errors.Is(err, service.ErrInvalidSource):
		return "Nguồn phải là nhập tay, CSV hoặc XLSX."
	case errors.Is(err, service.ErrUnknownCategory):
		return "Không có danh mục này."
	case errors.Is(err, service.ErrInvalidNote):
		return fmt.Sprintf("Ghi chú dài tối đa %d ký tự.", service.MaxNoteLength)
	case errors.Is(err, service.ErrInvalidSplit):
		return fmt.Sprintf("Mỗi phần phải lớn hơn 0, tối đa %d phần, và tổng các phần phải nhỏ hơn số tiền giao dịch.", service.MaxSplits)
	case errors.Is(err, service.ErrInvalidDebt):
		return "Hãy nhập người cho vay (tối đa 100 ký tự), số tiền lớn hơn 0 và ngày vay."
	case errors.Is(err, service.ErrInvalidPayment):
		return "Số tiền trả phải lớn hơn 0 và không quá số còn nợ của khoản vay."
	case errors.Is(err, service.ErrNoDebtPart):
		return "Số tiền trả vượt phần Nợ còn trống của giao dịch này."
	case errors.Is(err, service.ErrPaymentExists):
		return "Giao dịch này đã được ghi là trả cho khoản vay này rồi."
	case errors.Is(err, service.ErrInvalidFund):
		return "Hãy nhập tên nguồn, tối đa 100 ký tự."
	case errors.Is(err, service.ErrFundExists):
		return "Đã có nguồn với tên này."
	case errors.Is(err, service.ErrInvalidDeposit):
		return "Số tiền nạp phải lớn hơn 0, và khi ghi tay cần ngày nạp."
	case errors.Is(err, service.ErrNoInvestPart):
		return "Giao dịch này không còn đủ phần Đầu tư chưa ghi vào nguồn nào."
	case errors.Is(err, service.ErrDepositExists):
		return "Giao dịch này đã được ghi vào nguồn này rồi."
	case errors.Is(err, service.ErrInvalidInput):
		return "Không đọc được file sao kê. File cần một dòng tiêu đề có ngày, mô tả và số tiền (hoặc ghi nợ, ghi có)."
	}
	return "Lỗi máy chủ, hãy thử lại sau."
}

// webError gives the status and the Vietnamese message for a service error.
func webError(c *gin.Context, err error) (int, string) {
	if errors.Is(err, errPickCategory) {
		return http.StatusBadRequest, "Hãy chọn danh mục trước khi lưu."
	}
	if errors.Is(err, errSplitRow) {
		return http.StatusBadRequest, "Mỗi phần cần cả danh mục và số tiền."
	}
	if errors.Is(err, errSplitAmount) {
		return http.StatusBadRequest, "Nhập số tiền bằng đồng, ví dụ 45.000."
	}
	status, _ := errorStatus(c, err)
	return status, webMessage(err)
}

// WebHandler serves the web pages under /ui. It calls the same services as
// the JSON handlers; only the answer differs (HTML instead of JSON).
type WebHandler struct {
	tx    TransactionService
	stats StatsService
	imp   ImportService
	debts DebtService
	inv   InvestmentService
	now   func() time.Time // picks the month shown by default; tests pin it
}

// NewWebHandler returns a WebHandler that calls the given services.
func NewWebHandler(tx TransactionService, stats StatsService, imp ImportService, debts DebtService, inv InvestmentService) *WebHandler {
	return &WebHandler{tx: tx, stats: stats, imp: imp, debts: debts, inv: inv, now: time.Now}
}

// trendMonths is how many months the income/spending chart shows, ending at
// the month on the page.
const trendMonths = 6

// pageData is everything the templates show. Each page fills only its part.
type pageData struct {
	Page       string    // pageOverview, pageTransactions or pageImport: marks its sidebar link
	Path       string    // the page's URL, for the month picker
	Month      time.Time // first day of the month shown
	MonthValue string    // YYYY-MM, for the month picker, the links and the forms' hidden field
	Prev, Next string    // YYYY-MM
	Notice     notice

	// Overview
	Count    int   // transactions in the month
	Income   int64 // positive VND
	Expense  int64 // positive VND
	Net      int64 // Income - Expense
	Trend    trendChart
	Spending categoryList // Chi theo danh mục
	Earnings categoryList // Thu theo danh mục
	Shares   []shareRow   // Tỷ lệ trên tổng thu; nil when the month has no income

	// Transactions
	Filter      string // category code, filterNone, or "" for every category
	Rows        []txRow
	RowsIncome  int64 // totals of Rows, positive VND
	RowsExpense int64
	RowsSkipped int // internal transfers listed in Rows but left out of the totals

	// Transactions (category pickers) and import (add form)
	Categories []service.Category

	// Import
	Add  addForm
	Tags []tagHint

	// Login
	Login loginForm

	// Debts
	Lenders      []service.LenderDebts
	DebtTotal    int64      // still owed over every loan
	OpenDebts    []debtPick // loans still owed, oldest first: the payment form's choices
	PayPicker    txPicker   // the payment form's transactions
	BorrowPicker txPicker   // the loan form's transactions
	DebtForm     debtForm
	PayForm      payForm

	// Investments
	Funds         []fundPick
	FundTotal     int64    // put into every fund
	DepositPicker txPicker // the deposit form's transactions
	FundForm      fundForm
	DepositForm   depositForm

	badFilter bool // Filter named no category: answered with 400
}

// tagHint is one tag the import page lists: what to write in the transfer
// note, and the name of the category it picks.
type tagHint struct {
	Tag, Name string
}

// trendChart is the column chart of income and spending per month. Bar
// heights are a share of the top tick, computed on integers like every other
// percentage in the app; the float is only the CSS value.
type trendChart struct {
	Months []trendMonth
	Ticks  []chartTick // bottom to top; the first is the 0 baseline
	Empty  bool        // no income and no spending in any of the months
}

type trendMonth struct {
	Month      time.Time // first day of the month
	Income     int64
	Expense    int64
	IncomePct  float64 // bar height, % of the top tick
	ExpensePct float64
	Selected   bool // the month shown on the page
}

type chartTick struct {
	Pos   float64 // % from the bottom of the plot
	Label string  // compact: 0, 500K, 1.5M
}

// categoryList is one by-category panel of the overview, spending or income.
// Both panels use the same template ("catlist"); Income picks the series
// color and the words ("thu" instead of "chi").
type categoryList struct {
	Bars       []categoryBar
	Income     bool
	Month      time.Time // first day of the month, for the empty state
	MonthValue string    // YYYY-MM, for the links to the transactions page
}

// categoryBar is one row of a by-category chart. Width is relative to the
// largest category, so the ranked bars fill the space; Percent (the share of
// the month's total) is printed beside it.
type categoryBar struct {
	service.CategoryTotal
	Width float64
}

// txRow is one transaction with the code of its category, so the picker can
// mark the current one ("" when uncategorized).
type txRow struct {
	service.Transaction
	CategoryCode string
	CategoryName string    // "" when uncategorized
	Rest         int64     // what stays in the row's own category: Amount minus the parts
	Parts        []partRow // parts split off into other categories
	FormParts    []partRow // rows of the split popup: Parts, then blank rows
}

// partRow is one part split off a transaction, or a blank row of the popup.
type partRow struct {
	Code, Name string // "" when the category was deleted, or on a blank row
	Amount     int64  // signed like the transaction; 0 on a blank row
	Input      string // the amount as the popup's field shows it: 1.000.000
	Note       string // the part's note; "" when it has none
}

// notice is the banner at the top of the page.
type notice struct {
	Text   string
	Error  bool
	Import *service.ImportResult // set after an import: its row errors are listed
	Items  []string              // more lines to list, e.g. the rows that could not be saved
}

// addForm holds what was typed in the add form, so a mistake does not lose it.
type addForm struct {
	OccurredAt   string
	Kind         string // expense or income
	Amount       string
	Description  string
	Counterparty string
	Category     string            // category code; "" = pick automatically
	Note         string            // what the money was for (optional)
	Errors       map[string]string // field name -> what to fix
}

// Overview handles GET /ui?month=2026-11: the month's totals and charts.
func (h *WebHandler) Overview(c *gin.Context) {
	h.show(c, pageOverview, pageData{})
}

// Transactions handles GET /ui/transactions?month=2026-11&category=food: the
// month's transactions, all of them or one category's (category=none: the
// uncategorized ones), each with its category picker.
func (h *WebHandler) Transactions(c *gin.Context) {
	h.show(c, pageTransactions, pageData{Filter: c.Query("category")})
}

// ImportPage handles GET /ui/import: the statement upload and the add form.
func (h *WebHandler) ImportPage(c *gin.Context) {
	h.show(c, pageImport, pageData{})
}

// show answers the GET of page: the month in the query (the current month
// without it) and the notice of the form that redirected here.
func (h *WebHandler) show(c *gin.Context, page string, data pageData) {
	month := h.now()
	status := http.StatusOK

	if q := c.Query("month"); q != "" {
		m, err := time.Parse(monthLayout, q)
		if err != nil {
			status = http.StatusBadRequest
			data.Notice = notice{Text: "Tháng phải có dạng 2026-11.", Error: true}
		} else {
			month = m
		}
	}
	if text, ok := doneNotices[c.Query("done")]; ok && data.Notice.Text == "" {
		data.Notice = notice{Text: text}
	}
	h.render(c, page, status, month, data)
}

// Create handles the add form (POST /ui/transactions). On success it redirects
// to the transactions of the new one's month (post/redirect/get: reloading the
// page does not add it twice); on a mistake it shows the form again as typed.
func (h *WebHandler) Create(c *gin.Context) {
	form := addForm{
		OccurredAt:   c.PostForm("occurred_at"),
		Kind:         c.PostForm("kind"),
		Amount:       c.PostForm("amount"),
		Description:  c.PostForm("description"),
		Counterparty: c.PostForm("counterparty"),
		Category:     c.PostForm("category"),
		Note:         c.PostForm("note"),
		Errors:       map[string]string{},
	}
	month := h.formMonth(c)

	day, err := time.Parse(dateLayout, form.OccurredAt)
	if err != nil {
		form.Errors["occurred_at"] = "Hãy chọn ngày giao dịch."
	}
	if form.Kind != "expense" && form.Kind != "income" {
		form.Errors["kind"] = "Hãy chọn chi hoặc thu."
	}
	// The statement parser already reads "45.000", "45,000" or "45000 VND".
	amount, err := importer.ParseAmount(form.Amount)
	if err != nil || amount == 0 {
		form.Errors["amount"] = "Nhập số tiền bằng đồng, ví dụ 45.000."
	}
	if len(form.Errors) > 0 {
		h.render(c, pageImport, http.StatusBadRequest, month, pageData{Add: form})
		return
	}

	// The sign comes from the kind, whatever was typed.
	if amount < 0 {
		amount = -amount
	}
	if form.Kind == "expense" {
		amount = -amount
	}

	tx, err := h.tx.Create(c.Request.Context(), service.CreateTransactionInput{
		OccurredAt:   day,
		Amount:       amount,
		Description:  form.Description,
		Counterparty: form.Counterparty,
		CategoryCode: form.Category,
		Source:       "manual",
		Note:         form.Note,
	})
	if err != nil {
		status, msg := webError(c, err)
		var banner notice
		if field := addFormField(err); field != "" {
			form.Errors[field] = msg
		} else {
			banner = notice{Text: msg, Error: true}
		}
		h.render(c, pageImport, status, month, pageData{Add: form, Notice: banner})
		return
	}
	redirectTo(c, pageTransactions, tx.OccurredAt, "added", "")
}

// SaveRows handles the transactions table (POST /ui/transactions/save). The
// whole table is one form, so a row's fields carry its id in their names
// (category-12, note-12). "Lưu" on a row sends only=12 and saves that row.
// "Lưu tất cả" sends no only and saves every row whose category or note
// differs from what the page showed (orig-category-12, orig-note-12), so
// rows left alone are not marked as corrected. Each row is saved like the
// JSON PATCH: category, note, user_corrected and the learned rule. The
// answer goes back to the same list (month and category filter).
func (h *WebHandler) SaveRows(c *gin.Context) {
	month := h.formMonth(c)
	filter := c.PostForm("filter")
	fail := func(status int, text string, items []string) {
		h.render(c, pageTransactions, status, month, pageData{Filter: filter, Notice: notice{Text: text, Error: true, Items: items}})
	}
	if only := c.PostForm("only"); only != "" {
		id, err := strconv.ParseInt(only, 10, 64)
		if err != nil || id <= 0 {
			fail(http.StatusBadRequest, msgBadID, nil)
			return
		}
		if err := h.saveRow(c, id); err != nil {
			status, msg := webError(c, err)
			fail(status, msg, nil)
			return
		}
		redirectTo(c, pageTransactions, month, "corrected", filter)
		return
	}

	// Read every id first, so a bad one saves nothing.
	var changed []int64
	for _, raw := range c.PostFormArray("id") {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			fail(http.StatusBadRequest, msgBadID, nil)
			return
		}
		if rowChanged(c, id) {
			changed = append(changed, id)
		}
	}
	if len(changed) == 0 {
		redirectTo(c, pageTransactions, month, "nochange", filter)
		return
	}

	status, saved := http.StatusOK, 0
	failed := map[int64]string{}
	for _, id := range changed {
		if err := h.saveRow(c, id); err != nil {
			st, msg := webError(c, err)
			status, failed[id] = max(status, st), msg
			continue
		}
		saved++
	}
	if len(failed) == 0 {
		redirectTo(c, pageTransactions, month, "saved", filter)
		return
	}
	text := fmt.Sprintf("Đã lưu %d dòng, %d dòng chưa lưu được:", saved, len(failed))
	fail(status, text, h.rowLabels(c.Request.Context(), month, changed, failed))
}

// DeleteRow handles the Xoá button of the confirmation popup on a row
// (POST /ui/transactions/12/delete): it removes a transaction added by
// mistake. The row's own Xoá button only opens the popup, so one click never
// deletes. The answer goes back to the same list (month and category filter).
func (h *WebHandler) DeleteRow(c *gin.Context) {
	month := h.formMonth(c)
	filter := c.PostForm("filter")
	fail := func(status int, text string) {
		h.render(c, pageTransactions, status, month, pageData{Filter: filter, Notice: notice{Text: text, Error: true}})
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		fail(http.StatusBadRequest, msgBadID)
		return
	}
	if err := h.tx.Delete(c.Request.Context(), id); err != nil {
		status, msg := webError(c, err)
		fail(status, msg)
		return
	}
	redirectTo(c, pageTransactions, month, "deleted", filter)
}

// SplitRow handles the split popup on a row (POST /ui/transactions/12/split).
// Lưu: the filled rows become the parts split off the transaction, replacing
// the old ones; no filled row removes the split. Bỏ tách removes it whatever
// the rows hold. The answer goes back to the same list (month and filter).
func (h *WebHandler) SplitRow(c *gin.Context) {
	month := h.formMonth(c)
	filter := c.PostForm("filter")
	fail := func(err error) {
		status, msg := webError(c, err)
		h.render(c, pageTransactions, status, month, pageData{Filter: filter, Notice: notice{Text: msg, Error: true}})
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		h.render(c, pageTransactions, http.StatusBadRequest, month, pageData{Filter: filter, Notice: notice{Text: msgBadID, Error: true}})
		return
	}
	// Bỏ tách sends clear=1: the split goes, whatever the rows still hold.
	parts := []service.SplitInput{}
	if c.PostForm("clear") != "1" {
		parts, err = splitParts(c.PostFormArray("part-category"), c.PostFormArray("part-amount"),
			c.PostFormArray("part-note"))
		if err != nil {
			fail(err)
			return
		}
	}
	if _, err := h.tx.Split(c.Request.Context(), id, parts); err != nil {
		fail(err)
		return
	}
	redirectTo(c, pageTransactions, month, "split", filter)
}

// splitParts pairs the category, amount and note fields of the split popup,
// row by row. A row with all three empty is skipped; a row missing the
// category or the amount is errSplitRow, so nothing the user typed is dropped
// silently. A missing note field reads as an empty note; the service trims
// and checks it. Amounts are read like the add form ("1.000.000", "1000000
// VND") and sent positive: the service gives them the sign of the transaction.
func splitParts(codes, amounts, notes []string) ([]service.SplitInput, error) {
	if len(codes) != len(amounts) || len(notes) > len(codes) {
		return nil, errSplitRow
	}
	parts := []service.SplitInput{}
	for i := range codes {
		code, text := strings.TrimSpace(codes[i]), strings.TrimSpace(amounts[i])
		note := ""
		if i < len(notes) {
			note = notes[i]
		}
		if code == "" && text == "" && strings.TrimSpace(note) == "" {
			continue
		}
		if code == "" || text == "" {
			return nil, errSplitRow
		}
		amount, err := importer.ParseAmount(text)
		if err != nil {
			return nil, errSplitAmount
		}
		parts = append(parts, service.SplitInput{CategoryCode: code, Amount: amount, Note: note})
	}
	return parts, nil
}

// rowField names a field of row id in the transactions form: category-12.
func rowField(name string, id int64) string {
	return name + "-" + strconv.FormatInt(id, 10)
}

// rowChanged says whether the user changed the category or the note of row
// id since the page was shown.
func rowChanged(c *gin.Context, id int64) bool {
	for _, name := range []string{"category", "note"} {
		if c.PostForm(rowField(name, id)) != c.PostForm(rowField("orig-"+name, id)) {
			return true
		}
	}
	return false
}

// saveRow saves the category and the note sent for row id. A row still
// "Chưa phân loại" sends no category (its option is disabled): errPickCategory.
func (h *WebHandler) saveRow(c *gin.Context, id int64) error {
	code := c.PostForm(rowField("category", id))
	if code == "" {
		return errPickCategory
	}
	_, err := h.tx.UpdateCategory(c.Request.Context(), id, code, c.PostForm(rowField("note", id)))
	return err
}

// rowLabels turns the rows that failed to save into lines the user can
// find in the table: "02/11 CIRCLE K Q1: Không có danh mục này.", in the
// order they were sent. Without the month's list it falls back to the id.
func (h *WebHandler) rowLabels(ctx context.Context, month time.Time, order []int64, failed map[int64]string) []string {
	names := map[int64]string{}
	if txs, err := h.tx.ListByMonth(ctx, month); err == nil {
		for _, tx := range txs {
			names[tx.ID] = tx.OccurredAt.Format("02/01") + " " + tx.Description
		}
	}
	var out []string
	for _, id := range order {
		msg, ok := failed[id]
		if !ok {
			continue
		}
		name := names[id]
		if name == "" {
			name = "Giao dịch #" + strconv.FormatInt(id, 10)
		}
		out = append(out, name+": "+msg)
	}
	return out
}

// Import handles the upload form (POST /ui/imports) and shows the report,
// with every line that could not be imported, at the top of the import page.
func (h *WebHandler) Import(c *gin.Context) {
	f, format, err := openUpload(c) // first: it limits the body size before the form is read
	month := h.formMonth(c)
	fail := func(status int, text string) {
		h.render(c, pageImport, status, month, pageData{Notice: notice{Text: text, Error: true}})
	}
	var bad uploadError
	if errors.As(err, &bad) {
		text := "Hãy chọn file sao kê (.csv hoặc .xlsx)."
		if bad.tooLarge {
			text = fmt.Sprintf("File lớn hơn %d MB.", maxImportSize>>20)
		}
		fail(http.StatusBadRequest, text)
		return
	}
	if err != nil {
		fail(webError(c, err))
		return
	}
	defer f.Close()

	if format != service.FormatCSV && format != service.FormatXLSX {
		fail(http.StatusBadRequest, "Chỉ nhận file .csv hoặc .xlsx.")
		return
	}

	res, err := h.imp.Import(c.Request.Context(), f, format)
	if err != nil {
		fail(webError(c, err))
		return
	}

	text := fmt.Sprintf("Đã nhập %d giao dịch, bỏ qua %d giao dịch đã có.", res.Imported, res.Skipped)
	if n := len(res.Errors); n > 0 {
		text += fmt.Sprintf(" %d dòng không nhập được:", n)
	}
	h.render(c, pageImport, http.StatusOK, month, pageData{Notice: notice{Text: text, Import: &res}})
}

// CrossOriginGuard rejects state-changing requests that a browser sends from
// another site (CSRF). The app has no login, so without it any page the user
// opens could post a form to the API on localhost. It reads the browser's
// Sec-Fetch-Site / Origin headers; curl and other non-browser clients send
// neither and pass.
func CrossOriginGuard() gin.HandlerFunc {
	cop := http.NewCrossOriginProtection()
	return func(c *gin.Context) {
		if err := cop.Check(c.Request); err != nil {
			c.AbortWithStatusJSON(http.StatusForbidden, errorResponse{Error: "cross-origin request rejected"})
			return
		}
		c.Next()
	}
}

// render loads what page shows for the month into data and writes the page
// with status. When loading fails the page still shows, with the error in the
// banner.
func (h *WebHandler) render(c *gin.Context, page string, status int, month time.Time, data pageData) {
	from, next := service.MonthRange(month)
	data.Page, data.Path = page, pagePaths[page]
	data.Month = from
	data.MonthValue = from.Format(monthLayout)
	data.Prev = from.AddDate(0, -1, 0).Format(monthLayout)
	data.Next = next.Format(monthLayout)
	if data.Add.Kind == "" {
		data.Add = addForm{OccurredAt: h.now().Format(dateLayout), Kind: "expense"}
	}

	if err := h.load(c.Request.Context(), page, from, &data); err != nil {
		st, msg := webError(c, err)
		status = st
		data.Notice = notice{Text: "Không tải được dữ liệu " + monthInText(from) + ". " + msg, Error: true}
	} else if data.badFilter {
		status = http.StatusBadRequest
		data.Notice = notice{Text: "Không có danh mục này.", Error: true}
	}

	// Render into a buffer first: a template error then gives a clean 500
	// instead of half a page.
	var buf bytes.Buffer
	if err := pageTemplates[page].Execute(&buf, data); err != nil {
		slog.ErrorContext(c.Request.Context(), "render page", "page", page, "err", err)
		c.String(http.StatusInternalServerError, "internal error")
		return
	}
	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}

// load fills what page shows for the month that starts at month.
func (h *WebHandler) load(ctx context.Context, page string, month time.Time, data *pageData) error {
	switch page {
	case pageOverview:
		return h.loadOverview(ctx, month, data)
	case pageTransactions:
		return h.loadTransactions(ctx, month, data)
	case pageImport:
		return h.loadImport(ctx, data)
	case pageDebts:
		return h.loadDebts(ctx, data)
	case pageInvestments:
		return h.loadInvestments(ctx, data)
	}
	return nil
}

// loadOverview fills the totals, the charts and the number of transactions.
func (h *WebHandler) loadOverview(ctx context.Context, month time.Time, data *pageData) error {
	// One query for the chart's months; the last one is the month shown.
	totals, err := h.stats.Monthly(ctx, month.AddDate(0, -(trendMonths-1), 0), month)
	if err != nil {
		return err
	}
	data.Trend = newTrendChart(totals, month)
	last := data.Trend.Months[len(data.Trend.Months)-1]
	data.Income, data.Expense = last.Income, last.Expense
	data.Net = data.Income - data.Expense

	spending, err := h.stats.ByCategory(ctx, month)
	if err != nil {
		return err
	}
	earnings, err := h.stats.IncomeByCategory(ctx, month)
	if err != nil {
		return err
	}
	monthValue := month.Format(monthLayout)
	data.Spending = categoryList{Bars: newCategoryBars(spending), Month: month, MonthValue: monthValue}
	data.Earnings = categoryList{Bars: newCategoryBars(earnings), Income: true, Month: month, MonthValue: monthValue}

	split, err := h.stats.IncomeSplit(ctx, month)
	if err != nil {
		return err
	}
	data.Shares = newShareRows(split)

	txs, err := h.tx.ListByMonth(ctx, month)
	if err != nil {
		return err
	}
	data.Count = len(txs)
	return nil
}

// loadTransactions fills the categories and the month's transactions, newest
// first, keeping only data.Filter's category when it is set, and their totals.
// Internal transfers are listed but, like in the reports, not counted as
// income or expense, unless they are the category asked for.
func (h *WebHandler) loadTransactions(ctx context.Context, month time.Time, data *pageData) error {
	cats, err := h.tx.Categories(ctx)
	if err != nil {
		return err
	}
	data.Categories = cats
	byID := make(map[int64]service.Category, len(cats))
	known := data.Filter == "" || data.Filter == filterNone
	for _, cat := range cats {
		byID[cat.ID] = cat
		known = known || cat.Code == data.Filter
	}
	if !known {
		data.badFilter, data.Filter = true, ""
	}

	txs, err := h.tx.ListByMonth(ctx, month)
	if err != nil {
		return err
	}
	data.Rows = make([]txRow, 0, len(txs))
	for i := len(txs) - 1; i >= 0; i-- {
		row := newTxRow(txs[i], byID)
		// A split row counts per line: the rest in its own category, then
		// each part. The row shows when one line matches the filter, and the
		// totals add only the lines that match.
		lines := append([]partRow{{Code: row.CategoryCode, Amount: row.Rest}}, row.Parts...)
		shown := false
		for _, l := range lines {
			if !matchesFilter(l.Code, data.Filter) {
				continue
			}
			shown = true
			if l.Code == categorizer.CodeInternal && data.Filter != categorizer.CodeInternal {
				data.RowsSkipped++
				continue
			}
			if l.Amount > 0 {
				data.RowsIncome += l.Amount
			} else {
				data.RowsExpense -= l.Amount
			}
		}
		if shown {
			data.Rows = append(data.Rows, row)
		}
	}
	return nil
}

// newTxRow adds to tx what the transactions page shows: category codes and
// names, the parts and the rest, and the rows of the split popup.
func newTxRow(tx service.Transaction, byID map[int64]service.Category) txRow {
	row := txRow{Transaction: tx, Rest: tx.Amount}
	if tx.CategoryID != nil {
		cat := byID[*tx.CategoryID]
		row.CategoryCode, row.CategoryName = cat.Code, cat.Name
	}
	for _, s := range tx.Splits {
		part := partRow{Amount: s.Amount, Input: groupVND(absVND(s.Amount))}
		if s.Note != nil {
			part.Note = *s.Note
		}
		if s.CategoryID != nil {
			cat := byID[*s.CategoryID]
			part.Code, part.Name = cat.Code, cat.Name
		}
		row.Parts = append(row.Parts, part)
		row.Rest -= s.Amount
	}
	row.FormParts = append([]partRow(nil), row.Parts...)
	for n := 0; n < emptySplitRows && len(row.FormParts) < service.MaxSplits; n++ {
		row.FormParts = append(row.FormParts, partRow{})
	}
	return row
}

// absVND is the size of an amount, for the split popup, whose fields take
// positive amounts. Amounts are far from math.MinInt64, so -v cannot overflow.
func absVND(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// matchesFilter says whether a line in category code (one row, or one part
// of a split row) belongs on the transactions page filtered by filter (a
// category code, filterNone, or "" for all).
func matchesFilter(code, filter string) bool {
	switch filter {
	case "":
		return true
	case filterNone:
		return code == ""
	}
	return code == filter
}

// loadImport fills the categories of the add form and the tags the user can
// write in a transfer note, with the name of the category each one picks.
func (h *WebHandler) loadImport(ctx context.Context, data *pageData) error {
	cats, err := h.tx.Categories(ctx)
	if err != nil {
		return err
	}
	data.Categories = cats
	names := make(map[string]string, len(cats))
	for _, cat := range cats {
		names[cat.Code] = cat.Name
	}
	for _, t := range categorizer.DefaultTags {
		name := names[t.Code]
		if name == "" {
			name = t.Code // category not in the database yet
		}
		data.Tags = append(data.Tags, tagHint{Tag: strings.ToLower(t.Word), Name: name})
	}
	return nil
}

// newTrendChart lays out trendMonths months ending at last (a first day of a
// month). Months without transactions are missing from totals and get empty
// bars. The axis gets round ticks (0, 5M, 10M, 15M) whose top covers the
// largest bar.
func newTrendChart(totals []service.MonthTotal, last time.Time) trendChart {
	byMonth := make(map[string]service.MonthTotal, len(totals))
	for _, t := range totals {
		byMonth[t.Month.Format(monthLayout)] = t
	}

	var c trendChart
	var top int64
	first := last.AddDate(0, -(trendMonths - 1), 0)
	for i := range trendMonths {
		m := first.AddDate(0, i, 0)
		t := byMonth[m.Format(monthLayout)]
		c.Months = append(c.Months, trendMonth{Month: m, Income: t.Income, Expense: t.Expense, Selected: i == trendMonths-1})
		top = max(top, t.Income, t.Expense)
	}
	if top == 0 {
		c.Empty = true
		return c
	}

	step := niceStep(top, 4)
	steps := (top + step - 1) / step
	axisTop := step * steps
	for i := range steps + 1 {
		c.Ticks = append(c.Ticks, chartTick{Pos: service.Percent(i*step, axisTop), Label: compactVND(i * step)})
	}
	for i := range c.Months {
		c.Months[i].IncomePct = service.Percent(c.Months[i].Income, axisTop)
		c.Months[i].ExpensePct = service.Percent(c.Months[i].Expense, axisTop)
	}
	return c
}

// newCategoryBars sizes each category's bar against the largest one
// (the service returns them largest first).
func newCategoryBars(totals []service.CategoryTotal) []categoryBar {
	var largest int64
	for _, t := range totals {
		largest = max(largest, t.Amount)
	}
	out := make([]categoryBar, 0, len(totals))
	for _, t := range totals {
		out = append(out, categoryBar{CategoryTotal: t, Width: service.Percent(t.Amount, largest)})
	}
	return out
}

// shareRow is one line of the "Tỷ lệ trên tổng thu" panel: a budget group
// with its bar against the month's income.
type shareRow struct {
	service.IncomeShare
	Width float64 // bar length, % of income, kept within 0..100
	Mark  float64 // tick at the 50/30/20 limit or target, % of income; 0 = none
	Kept  bool    // money kept (saved, left over): drawn in the income hue
}

// newShareRows lists the groups; nil without income.
func newShareRows(split service.IncomeSplit) []shareRow {
	if split.Groups == nil {
		return nil
	}
	rows := make([]shareRow, 0, len(split.Groups))
	for _, s := range split.Groups {
		rows = append(rows, shareRow{
			IncomeShare: s,
			Width:       min(max(s.Percent, 0), 100),
			Mark:        max(s.Max, s.Min),
			Kept:        s.Group == service.GroupInvest || s.Group == service.GroupDebt || s.Group == service.GroupLeft,
		})
	}
	return rows
}

// niceStep returns a round tick step (1, 2, 2.5 or 5 times a power of ten)
// such that n steps reach at least top.
func niceStep(top, n int64) int64 {
	raw := (top + n - 1) / n
	mag := int64(1)
	for mag*10 <= raw {
		mag *= 10
	}
	for _, tenths := range []int64{10, 20, 25, 50} {
		if s := mag * tenths / 10; s >= raw {
			return s
		}
	}
	return mag * 10
}

// compactVND shortens an axis value the Vietnamese way: 500k, 1,5tr, 15tr,
// 1,2 tỷ. Ticks are round numbers, so one decimal is enough.
func compactVND(v int64) string {
	for _, u := range []struct {
		size   int64
		suffix string
	}{{1_000_000_000, " tỷ"}, {1_000_000, "tr"}, {1_000, "k"}} {
		if v >= u.size {
			tenths := v * 10 / u.size
			s := strconv.FormatInt(tenths/10, 10)
			if tenths%10 != 0 {
				s += "," + strconv.FormatInt(tenths%10, 10)
			}
			return s + u.suffix
		}
	}
	return strconv.FormatInt(v, 10)
}

// formMonth reads the month the form was sent from (hidden field "month"),
// so the answer shows the same month. It falls back to the current month.
func (h *WebHandler) formMonth(c *gin.Context) time.Time {
	if m, err := time.Parse(monthLayout, c.PostForm("month")); err == nil {
		return m
	}
	return h.now()
}

// redirectTo answers a successful form with 303 See Other, so the browser
// loads page for month with GET (and the category filter, when set).
func redirectTo(c *gin.Context, page string, month time.Time, done, filter string) {
	q := url.Values{"month": {month.Format(monthLayout)}, "done": {done}}
	if filter != "" {
		q.Set("category", filter)
	}
	c.Redirect(http.StatusSeeOther, pagePaths[page]+"?"+q.Encode())
}

// addFormField says which field of the add form a service error belongs to,
// so the message shows under that field; "" means the banner.
func addFormField(err error) string {
	switch {
	case errors.Is(err, service.ErrInvalidAmount):
		return "amount"
	case errors.Is(err, service.ErrInvalidDate):
		return "occurred_at"
	case errors.Is(err, service.ErrInvalidDescription):
		return "description"
	case errors.Is(err, service.ErrUnknownCategory):
		return "category"
	case errors.Is(err, service.ErrInvalidNote):
		return "note"
	}
	return ""
}

// formatVND writes an amount the way Vietnamese statements do: dots between
// thousands, a real minus sign and the đồng sign after a no-break space, so
// the number never wraps away from its unit: −1.250.000 ₫.
func formatVND(v int64) string {
	return groupVND(v) + " ₫"
}

// groupVND writes an amount with dots between thousands and a real minus
// sign, without the unit: −1.250.000. Form fields use it, the page uses
// formatVND.
func groupVND(v int64) string {
	u := uint64(v)
	sign := ""
	if v < 0 {
		u = uint64(-(v + 1)) + 1 // also right for math.MinInt64, whose negation overflows
		sign = "−"
	}
	digits := strconv.FormatUint(u, 10)

	var b strings.Builder
	b.WriteString(sign)
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(d)
	}
	return b.String()
}
