package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// errorResponse is the JSON body of every error answer.
type errorResponse struct {
	Error string `json:"error"`
}

// badRequest answers 400 with a message meant for the client.
func badRequest(c *gin.Context, msg string) {
	c.JSON(http.StatusBadRequest, errorResponse{Error: msg})
}

// writeError answers a service error as JSON with the status errorStatus picks.
func writeError(c *gin.Context, err error) {
	status, msg := errorStatus(c, err)
	c.JSON(status, errorResponse{Error: msg})
}

// errorStatus is the one place that turns a service error into an HTTP status
// and a message safe to show the client; the JSON API and the web pages share it.
// Unknown errors (database, network, ...) are logged and hidden behind a 500.
func errorStatus(c *gin.Context, err error) (int, string) {
	switch {
	case errors.Is(err, service.ErrNotFound):
		return http.StatusNotFound, err.Error()
	case errors.Is(err, service.ErrDuplicate), errors.Is(err, service.ErrPaymentExists),
		errors.Is(err, service.ErrFundExists), errors.Is(err, service.ErrDepositExists):
		return http.StatusConflict, err.Error()
	case errors.Is(err, service.ErrInvalidCredentials), errors.Is(err, service.ErrInvalidToken):
		return http.StatusUnauthorized, err.Error()
	case errors.Is(err, service.ErrInvalidAmount),
		errors.Is(err, service.ErrInvalidDate),
		errors.Is(err, service.ErrInvalidDescription),
		errors.Is(err, service.ErrInvalidSource),
		errors.Is(err, service.ErrUnknownCategory),
		errors.Is(err, service.ErrInvalidInput),
		errors.Is(err, service.ErrInvalidNote),
		errors.Is(err, service.ErrInvalidSplit),
		errors.Is(err, service.ErrInvalidDebt),
		errors.Is(err, service.ErrInvalidPayment),
		errors.Is(err, service.ErrNoDebtPart),
		errors.Is(err, service.ErrInvalidFund),
		errors.Is(err, service.ErrInvalidDeposit),
		errors.Is(err, service.ErrNoInvestPart):
		return http.StatusBadRequest, err.Error()
	default:
		slog.ErrorContext(c.Request.Context(), "request failed",
			"method", c.Request.Method, "path", c.FullPath(), "err", err)
		return http.StatusInternalServerError, "internal error"
	}
}
