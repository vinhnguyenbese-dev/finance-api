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

// Monthly handles GET /stats/monthly?from=2026-01&to=2026-11 (both months included).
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
			Expense:    t.Expense,
			Percent:    t.Percent,
		})
	}
	c.JSON(http.StatusOK, out)
}
