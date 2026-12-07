package handler

import (
	"context"
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/importer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// DebtService is what the debts page needs from the service layer.
type DebtService interface {
	CreateDebt(ctx context.Context, in service.CreateDebtInput) (int64, error)
	Pay(ctx context.Context, in service.PayInput) error
	Balances(ctx context.Context) ([]service.LenderDebts, error)
	PayableTransactions(ctx context.Context) ([]service.PayableTransaction, error)
}

// debtForm holds what was typed in the new-loan form, so a mistake does not lose it.
type debtForm struct {
	Lender     string
	Principal  string
	BorrowedOn string // YYYY-MM-DD
	Note       string
	Errors     map[string]string // field name -> what to fix
}

// payManual is the payment form's choice for a repayment made by hand, not
// through a transaction in the book.
const payManual = "manual"

// payForm holds what was picked in the payment form.
type payForm struct {
	Sent          bool  // the form came back with a mistake: keep its choices
	DebtID        int64 // 0: the oldest loan still owed
	TransactionID int64 // 0: paid by hand
	Amount        string
	PaidOn        string // YYYY-MM-DD, when paid by hand
	Note          string
}

// debtPick is one loan the payment form offers.
type debtPick struct {
	service.Debt
	Selected bool
}

// Debts handles GET /ui/debts: every loan by lender, what is left to pay,
// and the forms to record a loan or a repayment.
func (h *WebHandler) Debts(c *gin.Context) {
	today := h.now().Format(dateLayout)
	h.show(c, pageDebts, pageData{DebtForm: debtForm{BorrowedOn: today}, PayForm: payForm{PaidOn: today}})
}

// CreateDebt handles the new-loan form (POST /ui/debts). On success it
// redirects back to the debts page; on a mistake it shows the form as typed.
func (h *WebHandler) CreateDebt(c *gin.Context) {
	form := debtForm{
		Lender:     c.PostForm("lender"),
		Principal:  c.PostForm("principal"),
		BorrowedOn: c.PostForm("borrowed_on"),
		Note:       c.PostForm("note"),
		Errors:     map[string]string{},
	}
	month := h.formMonth(c)

	borrowed, err := time.Parse(dateLayout, form.BorrowedOn)
	if err != nil {
		form.Errors["borrowed_on"] = "Hãy chọn ngày vay."
	}
	// The statement parser already reads "500.000", "500,000" or "500000 VND".
	principal, err := importer.ParseAmount(form.Principal)
	if err != nil || principal <= 0 {
		form.Errors["principal"] = "Nhập số tiền bằng đồng, ví dụ 500.000."
	}
	if len(form.Errors) > 0 {
		h.render(c, pageDebts, http.StatusBadRequest, month, pageData{DebtForm: form})
		return
	}

	in := service.CreateDebtInput{Lender: form.Lender, Principal: principal, BorrowedOn: borrowed}
	if form.Note != "" {
		in.Note = &form.Note
	}
	if _, err := h.debts.CreateDebt(c.Request.Context(), in); err != nil {
		status, msg := webError(c, err)
		h.render(c, pageDebts, status, month, pageData{DebtForm: form, Notice: notice{Text: msg, Error: true}})
		return
	}
	redirectTo(c, pageDebts, month, "debt-added", "")
}

// PayDebt handles the payment form (POST /ui/debts/pay): part of a
// transaction in the debt category pays back one loan, or (transaction_id
// "manual") money paid by hand on paid_on.
func (h *WebHandler) PayDebt(c *gin.Context) {
	month := h.formMonth(c)
	form := payForm{Sent: true, Amount: c.PostForm("amount"), PaidOn: c.PostForm("paid_on"), Note: c.PostForm("note")}
	form.DebtID, _ = strconv.ParseInt(c.PostForm("debt_id"), 10, 64)
	via := c.PostForm("transaction_id")
	if via != payManual {
		form.TransactionID, _ = strconv.ParseInt(via, 10, 64)
	}

	fail := func(status int, text string) {
		h.render(c, pageDebts, status, month, pageData{PayForm: form, Notice: notice{Text: text, Error: true}})
	}
	if form.DebtID <= 0 {
		fail(http.StatusBadRequest, "Hãy chọn khoản vay.")
		return
	}
	in := service.PayInput{DebtID: form.DebtID}
	if via == payManual {
		paidOn, err := time.Parse(dateLayout, form.PaidOn)
		if err != nil {
			fail(http.StatusBadRequest, "Hãy chọn ngày trả.")
			return
		}
		in.PaidOn = paidOn
	} else {
		if form.TransactionID <= 0 {
			fail(http.StatusBadRequest, "Hãy chọn giao dịch trả, hoặc chọn trả tay.")
			return
		}
		in.TransactionID = &form.TransactionID
	}
	amount, err := importer.ParseAmount(form.Amount)
	if err != nil {
		fail(http.StatusBadRequest, "Nhập số tiền bằng đồng, ví dụ 100.000.")
		return
	}
	in.Amount = amount
	if form.Note != "" {
		in.Note = &form.Note
	}
	if err := h.debts.Pay(c.Request.Context(), in); err != nil {
		status, msg := webError(c, err)
		fail(status, msg)
		return
	}
	redirectTo(c, pageDebts, month, "debt-paid", "")
}

// loadDebts fills the loans by lender, the total still owed, and the choices
// of the payment form. The loan picked by default is the one the form sent
// back, or else the oldest one still owed.
func (h *WebHandler) loadDebts(ctx context.Context, data *pageData) error {
	lenders, err := h.debts.Balances(ctx)
	if err != nil {
		return err
	}
	data.Lenders = lenders
	data.OpenDebts = nil
	for _, l := range lenders {
		data.DebtTotal += l.Remaining
		for _, d := range l.Debts {
			if d.Remaining > 0 {
				data.OpenDebts = append(data.OpenDebts, debtPick{Debt: d})
			}
		}
	}
	sort.SliceStable(data.OpenDebts, func(i, j int) bool {
		return data.OpenDebts[i].BorrowedOn.Before(data.OpenDebts[j].BorrowedOn)
	})
	picked := 0
	for i, d := range data.OpenDebts {
		if d.ID == data.PayForm.DebtID {
			picked = i
		}
	}
	if len(data.OpenDebts) > 0 {
		data.OpenDebts[picked].Selected = true
	}

	data.Payable, err = h.debts.PayableTransactions(ctx)
	if err != nil {
		return err
	}
	// A fresh form goes through the newest transfer that can still pay.
	if !data.PayForm.Sent && len(data.Payable) > 0 {
		data.PayForm.TransactionID = data.Payable[0].ID
	}
	return nil
}
