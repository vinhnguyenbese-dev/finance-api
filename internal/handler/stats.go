package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// StatsService is what StatsHandler needs. *service.StatsService satisfies it.
type StatsService interface {
	Monthly(ctx context.Context, from, to time.Time) ([]service.MonthTotal, error)
	ByCategory(ctx context.Context, month time.Time) ([]service.CategoryTotal, error)
	IncomeByCategory(ctx context.Context, month time.Time) ([]service.CategoryTotal, error)
	IncomeSplit(ctx context.Context, month time.Time) (service.IncomeSplit, error)
}

// StatsHandler serves /stats.
type StatsHandler struct {
	svc StatsService
}

// NewStatsHandler returns a StatsHandler that calls svc.
func NewStatsHandler(svc StatsService) *StatsHandler {
	return &StatsHandler{svc: svc}
}

type monthTotalResponse struct {
	Month   string `json:"month"` // YYYY-MM
	Income  int64  `json:"income"`
	Expense int64  `json:"expense"`
	Net     int64  `json:"net"` // income - expense
}

type categoryTotalResponse struct {
	CategoryID *int64  `json:"category_id"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	Expense    int64   `json:"expense"`
	Percent    float64 `json:"percent"`
}

type incomeShareResponse struct {
	Group     string  `json:"group" example:"need"` // need, want, invest, debt, "" (uncategorized), left, saving
	Name      string  `json:"name" example:"Thiết yếu"`
	Amount    int64   `json:"amount" example:"4000000"`   // VND; left and saving are negative when spending exceeds income
	Percent   float64 `json:"percent" example:"40"`       // share of income
	Max       float64 `json:"max,omitempty" example:"50"` // 50/30/20 limit: at most
	Min       float64 `json:"min,omitempty"`              // 50/30/20 target: at least
	OffTarget bool    `json:"off_target"`
}

type incomeSplitResponse struct {
	Month  string                `json:"month" example:"2026-11"`
	Income int64                 `json:"income" example:"10000000"`
	Groups []incomeShareResponse `json:"groups"`           // need, want, invest, debt, uncategorized (when any), left; empty without income
	Saving *incomeShareResponse  `json:"saving,omitempty"` // invest + debt + left; absent without income
}

// Monthly handles GET /stats/monthly?from=2026-01&to=2026-11 (both months included).
//
// @Summary   Income, expense and net per month
// @Tags      stats
// @Produce   json
// @Param     from  query     string  true  "First month, YYYY-MM"           example(2026-01)
// @Param     to    query     string  true  "Last month (included), YYYY-MM"  example(2026-11)
// @Success   200   {array}   monthTotalResponse
// @Failure   400   {object}  errorResponse
// @Failure   500   {object}  errorResponse
// @Security  BearerAuth
// @Router    /stats/monthly [get]
func (h *StatsHandler) Monthly(c *gin.Context) {
	from, errFrom := time.Parse(monthLayout, c.Query("from"))
	to, errTo := time.Parse(monthLayout, c.Query("to"))
	if errFrom != nil || errTo != nil {
		badRequest(c, "query from and to are required and must look like 2026-11")
		return
	}

	totals, err := h.svc.Monthly(c.Request.Context(), from, to)
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]monthTotalResponse, 0, len(totals))
	for _, m := range totals {
		out = append(out, monthTotalResponse{
			Month:   m.Month.Format(monthLayout),
			Income:  m.Income,
			Expense: m.Expense,
			Net:     m.Income - m.Expense,
		})
	}
	c.JSON(http.StatusOK, out)
}

// ByCategory handles GET /stats/categories?month=2026-11.
//
// @Summary   Expense per category in a month
// @Tags      stats
// @Produce   json
// @Param     month  query     string  true  "Month as YYYY-MM"  example(2026-11)
// @Success   200    {array}   categoryTotalResponse
// @Failure   400    {object}  errorResponse
// @Failure   500    {object}  errorResponse
// @Security  BearerAuth
// @Router    /stats/categories [get]
func (h *StatsHandler) ByCategory(c *gin.Context) {
	month, err := time.Parse(monthLayout, c.Query("month"))
	if err != nil {
		badRequest(c, "query month is required and must look like 2026-11")
		return
	}

	totals, err := h.svc.ByCategory(c.Request.Context(), month)
	if err != nil {
		writeError(c, err)
		return
	}
	out := make([]categoryTotalResponse, 0, len(totals))
	for _, t := range totals {
		out = append(out, categoryTotalResponse{
			CategoryID: t.CategoryID,
			Code:       t.Code,
			Name:       t.Name,
			Expense:    t.Amount,
			Percent:    t.Percent,
		})
	}
	c.JSON(http.StatusOK, out)
}

// IncomeSplit handles GET /stats/income-split?month=2026-11.
//
// @Summary      Spending as shares of income (50/30/20)
// @Description  Splits the month's spending into needs, wants, investment and debt by each category's budget group, as percentages of the month's income, with what is left. Internal transfers are left out. The 50/30/20 rule sets at most 50% for needs, 30% for wants, and at least 20% saved (investment, debt and what is left).
// @Tags         stats
// @Produce      json
// @Param        month  query     string  true  "Month as YYYY-MM"  example(2026-11)
// @Success      200    {object}  incomeSplitResponse
// @Failure      400    {object}  errorResponse
// @Failure      500    {object}  errorResponse
// @Security  BearerAuth
// @Router       /stats/income-split [get]
func (h *StatsHandler) IncomeSplit(c *gin.Context) {
	month, err := time.Parse(monthLayout, c.Query("month"))
	if err != nil {
		badRequest(c, "query month is required and must look like 2026-11")
		return
	}

	split, err := h.svc.IncomeSplit(c.Request.Context(), month)
	if err != nil {
		writeError(c, err)
		return
	}
	out := incomeSplitResponse{Month: month.Format(monthLayout), Income: split.Income, Groups: []incomeShareResponse{}}
	for _, g := range split.Groups {
		out.Groups = append(out.Groups, incomeShare(g))
	}
	if split.Groups != nil {
		saving := incomeShare(split.Saving)
		out.Saving = &saving
	}
	c.JSON(http.StatusOK, out)
}

func incomeShare(s service.IncomeShare) incomeShareResponse {
	return incomeShareResponse{Group: s.Group, Name: s.Name, Amount: s.Amount, Percent: s.Percent,
		Max: s.Max, Min: s.Min, OffTarget: s.OffTarget}
}
