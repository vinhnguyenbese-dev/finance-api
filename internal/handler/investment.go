package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/importer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// InvestmentService is what the investments page needs from the service layer.
type InvestmentService interface {
	CreateFund(ctx context.Context, name string, note *string) (int64, error)
	Deposit(ctx context.Context, in service.DepositInput) error
	Funds(ctx context.Context) ([]service.Fund, int64, error)
	DepositableTransactions(ctx context.Context) ([]service.TransactionChoice, error)
}

// depositManual is the deposit form's choice for money recorded by hand,
// not through a transaction in the book.
const depositManual = "manual"

// fundForm holds what was typed in the new-fund form, so a mistake does not lose it.
type fundForm struct {
	Name string
	Note string
}

// depositForm holds what was picked in the deposit form.
type depositForm struct {
	Sent          bool  // the form came back with a mistake: keep its choices
	FundID        int64 // 0: none picked yet
	TransactionID int64 // 0: recorded by hand
	Amount        string
	DepositedOn   string // YYYY-MM-DD, when recorded by hand
	Note          string
}

// fundPick is one fund: a row of the table and a choice of the deposit form.
type fundPick struct {
	service.Fund
	Selected bool
}

// Investments handles GET /ui/investments: every fund with how much went
// into it, and the forms to create a fund or record a deposit.
func (h *WebHandler) Investments(c *gin.Context) {
	h.show(c, pageInvestments, pageData{DepositForm: depositForm{DepositedOn: h.now().Format(dateLayout)}})
}

// CreateFund handles the new-fund form (POST /ui/investments).
func (h *WebHandler) CreateFund(c *gin.Context) {
	month := h.formMonth(c)
	form := fundForm{Name: c.PostForm("name"), Note: c.PostForm("note")}
	var note *string
	if form.Note != "" {
		note = &form.Note
	}
	if _, err := h.inv.CreateFund(c.Request.Context(), form.Name, note); err != nil {
		status, msg := webError(c, err)
		h.render(c, pageInvestments, status, month, pageData{FundForm: form, Notice: notice{Text: msg, Error: true}})
		return
	}
	redirectTo(c, pageInvestments, month, "fund-added", "")
}

// Deposit handles the deposit form (POST /ui/investments/deposit): part of a
// transaction in the invest category goes into one fund, or (transaction_id
// "manual") money recorded by hand on deposited_on.
func (h *WebHandler) Deposit(c *gin.Context) {
	month := h.formMonth(c)
	form := depositForm{Sent: true, Amount: c.PostForm("amount"), DepositedOn: c.PostForm("deposited_on"), Note: c.PostForm("note")}
	form.FundID, _ = strconv.ParseInt(c.PostForm("fund_id"), 10, 64)
	via := c.PostForm("transaction_id")
	if via != depositManual {
		form.TransactionID, _ = strconv.ParseInt(via, 10, 64)
	}

	fail := func(status int, text string) {
		h.render(c, pageInvestments, status, month, pageData{DepositForm: form, Notice: notice{Text: text, Error: true}})
	}
	if form.FundID <= 0 {
		fail(http.StatusBadRequest, "Hãy chọn nguồn.")
		return
	}
	in := service.DepositInput{FundID: form.FundID}
	if via == depositManual {
		on, err := time.Parse(dateLayout, form.DepositedOn)
		if err != nil {
			fail(http.StatusBadRequest, "Hãy chọn ngày nạp.")
			return
		}
		in.DepositedOn = on
	} else {
		if form.TransactionID <= 0 {
			fail(http.StatusBadRequest, "Hãy chọn giao dịch, hoặc chọn ghi tay.")
			return
		}
		in.TransactionID = &form.TransactionID
	}
	amount, err := importer.ParseAmount(form.Amount)
	if err != nil {
		fail(http.StatusBadRequest, "Nhập số tiền bằng đồng, ví dụ 1.000.000.")
		return
	}
	in.Amount = amount
	if form.Note != "" {
		in.Note = &form.Note
	}
	if err := h.inv.Deposit(c.Request.Context(), in); err != nil {
		status, msg := webError(c, err)
		fail(status, msg)
		return
	}
	redirectTo(c, pageInvestments, month, "deposited", "")
}

// loadInvestments fills the funds, their total, and the choices of the
// deposit form. A fresh form goes through the newest invest transfer that
// is still free.
func (h *WebHandler) loadInvestments(ctx context.Context, data *pageData) error {
	funds, total, err := h.inv.Funds(ctx)
	if err != nil {
		return err
	}
	data.FundTotal = total
	data.Funds = make([]fundPick, 0, len(funds))
	for _, f := range funds {
		data.Funds = append(data.Funds, fundPick{Fund: f, Selected: f.ID == data.DepositForm.FundID})
	}

	free, err := h.inv.DepositableTransactions(ctx)
	if err != nil {
		return err
	}
	if !data.DepositForm.Sent && len(free) > 0 {
		data.DepositForm.TransactionID = free[0].ID
	}
	data.DepositPicker = txPicker{
		Key: "deposit", Label: "Nạp qua", NoneValue: depositManual,
		NoneTitle: "Ghi tay", NoneHint: "Tiền đã bỏ vào trước khi dùng sổ, hoặc tiền mặt. Dùng ngày nạp bên dưới.",
		AmountWord: "còn", Options: free, Selected: data.DepositForm.TransactionID,
	}
	return nil
}
