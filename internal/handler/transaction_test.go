package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// fakeTxService returns canned answers so handler tests need no database.
type fakeTxService struct {
	err error
}

func (f fakeTxService) Create(_ context.Context, in service.CreateTransactionInput) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	return service.Transaction{ID: 1, OccurredAt: in.OccurredAt, Amount: in.Amount, Description: in.Description, Source: in.Source}, nil
}

func (f fakeTxService) ListByMonth(context.Context, time.Time) ([]service.Transaction, error) {
	return nil, f.err
}

func (f fakeTxService) UpdateCategory(_ context.Context, id int64, _, _ string) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	cat := int64(2)
	return service.Transaction{ID: id, CategoryID: &cat, UserCorrected: true}, nil
}

func (f fakeTxService) Categories(context.Context) ([]service.Category, error) {
	return nil, f.err
}

func (f fakeTxService) Delete(context.Context, int64) error {
	return f.err
}

func newTestRouter(svc TransactionService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTransactionHandler(svc)
	r.POST("/transactions", h.Create)
	r.GET("/transactions", h.List)
	r.PATCH("/transactions/:id/category", h.UpdateCategory)
	return r
}

func TestTransactionHandler(t *testing.T) {
	tests := []struct {
		name       string
		svcErr     error
		method     string
		path       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "create ok", method: http.MethodPost, path: "/transactions",
			body:       `{"occurred_at":"2026-11-20","amount":-45000,"description":"CIRCLE K"}`,
			wantStatus: http.StatusCreated, wantBody: `"occurred_at":"2026-11-20"`},
		{name: "create broken json", method: http.MethodPost, path: "/transactions",
			body: `{"amount":`, wantStatus: http.StatusBadRequest, wantBody: "invalid JSON body"},
		{name: "create bad date", method: http.MethodPost, path: "/transactions",
			body:       `{"occurred_at":"20/11/2026","amount":-1,"description":"x"}`,
			wantStatus: http.StatusBadRequest, wantBody: "occurred_at"},
		{name: "create unknown category", svcErr: service.ErrUnknownCategory, method: http.MethodPost, path: "/transactions",
			body:       `{"occurred_at":"2026-11-20","amount":-1,"description":"x","category":"nope"}`,
			wantStatus: http.StatusBadRequest},
		{name: "db error is hidden", svcErr: errors.New("dial tcp: secret host"), method: http.MethodPost, path: "/transactions",
			body:       `{"occurred_at":"2026-11-20","amount":-1,"description":"x"}`,
			wantStatus: http.StatusInternalServerError, wantBody: `"internal error"`},
		{name: "list empty month gives []", method: http.MethodGet, path: "/transactions?month=2026-11",
			wantStatus: http.StatusOK, wantBody: "[]"},
		{name: "list without month", method: http.MethodGet, path: "/transactions",
			wantStatus: http.StatusBadRequest},
		{name: "patch ok", method: http.MethodPatch, path: "/transactions/7/category",
			body: `{"category":"move"}`, wantStatus: http.StatusOK, wantBody: `"user_corrected":true`},
		{name: "patch not found", svcErr: service.ErrNotFound, method: http.MethodPatch, path: "/transactions/999/category",
			body: `{"category":"move"}`, wantStatus: http.StatusNotFound},
		{name: "patch bad id", method: http.MethodPatch, path: "/transactions/abc/category",
			body: `{"category":"move"}`, wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newTestRouter(fakeTxService{err: tt.svcErr})
			w := httptest.NewRecorder()
			req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")

			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d; body %s", w.Code, tt.wantStatus, w.Body)
			}
			if !strings.Contains(w.Body.String(), tt.wantBody) {
				t.Errorf("body %s does not contain %s", w.Body, tt.wantBody)
			}
			if strings.Contains(w.Body.String(), "secret host") {
				t.Errorf("database error leaked to client: %s", w.Body)
			}
		})
	}
}
