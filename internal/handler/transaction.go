package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// Date layouts. Go layouts are a fixed sample date (2006-01-02), not symbols like yyyy-MM.
const (
	dateLayout  = "2006-01-02"
	monthLayout = "2006-01"
)

// TransactionService is what the transaction handlers need.
// *service.TransactionService satisfies it; tests pass a fake.
type TransactionService interface {
	Create(ctx context.Context, in service.CreateTransactionInput) (service.Transaction, error)
	ListByMonth(ctx context.Context, month time.Time) ([]service.Transaction, error)
	UpdateCategory(ctx context.Context, id int64, code, note string) (service.Transaction, error)
	Categories(ctx context.Context) ([]service.Category, error)
	Delete(ctx context.Context, id int64) error
	Split(ctx context.Context, id int64, parts []service.SplitInput) (service.Transaction, error)
}

// TransactionHandler serves /transactions and /categories.
type TransactionHandler struct {
	svc TransactionService
}

// NewTransactionHandler returns a TransactionHandler that calls svc.
func NewTransactionHandler(svc TransactionService) *TransactionHandler {
	return &TransactionHandler{svc: svc}
}

type createTransactionRequest struct {
	OccurredAt   string `json:"occurred_at" binding:"required" example:"2026-11-20"` // YYYY-MM-DD
	Amount       int64  `json:"amount" binding:"required" example:"-45000"`          // VND, negative = expense
	Description  string `json:"description" binding:"required" example:"GRAB FOOD 12345"`
	Counterparty string `json:"counterparty" example:"GRAB FOOD"`
	Category     string `json:"category" example:"food"`          // category code, e.g. "food"
	Note         string `json:"note" example:"ăn trưa với khách"` // what the money was for (optional)
}

type updateCategoryRequest struct {
	Category string `json:"category" binding:"required" example:"food"`
	Note     string `json:"note" example:"ăn trưa với khách"` // what the money was for; empty clears it
}

type transactionResponse struct {
	ID            int64   `json:"id"`
	OccurredAt    string  `json:"occurred_at"`
	Amount        int64   `json:"amount"`
	Description   string  `json:"description"`
	Counterparty  *string `json:"counterparty"`
	CategoryID    *int64  `json:"category_id"`
	Source        string  `json:"source"`
	ExternalRef   *string `json:"external_ref"`
	UserCorrected bool    `json:"user_corrected"`
	Note          *string `json:"note"` // what the money was for, written by the user
	// Parts split off into other categories; [] when not split. The
	// transaction's own category holds what is left: amount minus the parts.
	Splits []splitResponse `json:"splits"`
}

type splitResponse struct {
	CategoryID *int64  `json:"category_id"`
	Amount     int64   `json:"amount" example:"-1000000"` // VND, same sign as the transaction
	Note       *string `json:"note" example:"tra no thang 11"`
}

type splitRequest struct {
	// Parts to split off; they replace the current ones, and [] removes the split.
	Splits []splitPart `json:"splits"`
}

type splitPart struct {
	Category string `json:"category" example:"debt"`        // category code
	Amount   int64  `json:"amount" example:"1000000"`       // VND, positive; takes the sign of the transaction
	Note     string `json:"note" example:"tra no thang 11"` // optional, at most 255 characters
}

type categoryResponse struct {
	ID   int64  `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

// Create handles POST /transactions.
//
// @Summary      Create a transaction
// @Description  Records a manual transaction. Without a category the categorizer picks one (tags, learned rules, then keywords).
// @Tags         transactions
// @Accept       json
// @Produce      json
// @Param        body  body      createTransactionRequest  true  "New transaction"
// @Success      201   {object}  transactionResponse
// @Failure      400   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security  BearerAuth
// @Router       /transactions [post]
func (h *TransactionHandler) Create(c *gin.Context) {
	var req createTransactionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body: occurred_at, amount (non-zero) and description are required")
		return
	}
	day, err := time.Parse(dateLayout, req.OccurredAt)
	if err != nil {
		badRequest(c, "occurred_at must look like 2026-11-20")
		return
	}

	tx, err := h.svc.Create(c.Request.Context(), service.CreateTransactionInput{
		OccurredAt:   day,
		Amount:       req.Amount,
		Description:  req.Description,
		Counterparty: req.Counterparty,
		CategoryCode: req.Category,
		Note:         req.Note,
		Source:       "manual",
	})
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toTransactionResponse(tx))
}

// List handles GET /transactions?month=2026-11.
//
// @Summary   List transactions of a month
// @Tags      transactions
// @Produce   json
// @Param     month  query     string  true  "Month as YYYY-MM"  example(2026-11)
// @Success   200    {array}   transactionResponse
// @Failure   400    {object}  errorResponse
// @Failure   500    {object}  errorResponse
// @Security  BearerAuth
// @Router    /transactions [get]
func (h *TransactionHandler) List(c *gin.Context) {
	month, err := time.Parse(monthLayout, c.Query("month"))
	if err != nil {
		badRequest(c, "query month is required and must look like 2026-11")
		return
	}

	txs, err := h.svc.ListByMonth(c.Request.Context(), month)
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]transactionResponse, 0, len(txs))
	for _, tx := range txs {
		out = append(out, toTransactionResponse(tx))
	}
	c.JSON(http.StatusOK, out)
}

// UpdateCategory handles PATCH /transactions/:id/category.
//
// @Summary      Correct the category of a transaction
// @Description  Marks the transaction as user-corrected and learns the rule "this counterparty -> this category". The note (what the money was for, at most 255 characters) is saved too; an empty note clears it.
// @Tags         transactions
// @Accept       json
// @Produce      json
// @Param        id    path      int                    true  "Transaction ID"
// @Param        body  body      updateCategoryRequest  true  "New category code"
// @Success      200   {object}  transactionResponse
// @Failure      400   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security  BearerAuth
// @Router       /transactions/{id}/category [patch]
func (h *TransactionHandler) UpdateCategory(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(c, "id must be a positive integer")
		return
	}
	var req updateCategoryRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, `invalid JSON body: {"category": "food"} is required`)
		return
	}

	tx, err := h.svc.UpdateCategory(c.Request.Context(), id, req.Category, req.Note)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, toTransactionResponse(tx))
}

// Split handles PUT /transactions/:id/splits.
//
// @Summary      Split a transaction into parts
// @Description  Replaces the parts split off a transaction into other categories, for example 3,000,000 sent to mum as 2,000,000 monthly support plus 1,000,000 debt repayment. Amounts are positive and take the sign of the transaction. The transaction keeps its own category for what is left, which must stay above zero: at most 5 parts, together below the amount. An empty list removes the split. Splitting learns no rule.
// @Tags         transactions
// @Accept       json
// @Produce      json
// @Param        id    path      int           true  "Transaction ID"
// @Param        body  body      splitRequest  true  "Parts to split off"
// @Success      200   {object}  transactionResponse
// @Failure      400   {object}  errorResponse
// @Failure      404   {object}  errorResponse
// @Failure      500   {object}  errorResponse
// @Security     BearerAuth
// @Router       /transactions/{id}/splits [put]
func (h *TransactionHandler) Split(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		badRequest(c, "id must be a positive integer")
		return
	}
	var req splitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, `invalid JSON body: {"splits": [{"category": "debt", "amount": 1000000}]} is required`)
		return
	}

	parts := make([]service.SplitInput, 0, len(req.Splits))
	for _, p := range req.Splits {
		parts = append(parts, service.SplitInput{CategoryCode: p.Category, Amount: p.Amount, Note: p.Note})
	}
	tx, err := h.svc.Split(c.Request.Context(), id, parts)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, toTransactionResponse(tx))
}

// Categories handles GET /categories.
//
// @Summary   List categories
// @Tags      categories
// @Produce   json
// @Success   200  {array}   categoryResponse
// @Failure   500  {object}  errorResponse
// @Security  BearerAuth
// @Router    /categories [get]
func (h *TransactionHandler) Categories(c *gin.Context) {
	cats, err := h.svc.Categories(c.Request.Context())
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]categoryResponse, 0, len(cats))
	for _, cat := range cats {
		out = append(out, categoryResponse{ID: cat.ID, Code: cat.Code, Name: cat.Name})
	}
	c.JSON(http.StatusOK, out)
}

func toTransactionResponse(tx service.Transaction) transactionResponse {
	return transactionResponse{
		ID:            tx.ID,
		OccurredAt:    tx.OccurredAt.Format(dateLayout),
		Amount:        tx.Amount,
		Description:   tx.Description,
		Counterparty:  tx.Counterparty,
		CategoryID:    tx.CategoryID,
		Source:        tx.Source,
		ExternalRef:   tx.ExternalRef,
		UserCorrected: tx.UserCorrected,
		Note:          tx.Note,
		Splits:        toSplitResponses(tx.Splits),
	}
}

// toSplitResponses always gives a list, so JSON has [] instead of null.
func toSplitResponses(splits []service.Split) []splitResponse {
	out := make([]splitResponse, 0, len(splits))
	for _, s := range splits {
		out = append(out, splitResponse{CategoryID: s.CategoryID, Amount: s.Amount, Note: s.Note})
	}
	return out
}
