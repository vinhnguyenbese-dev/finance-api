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
	err   error
	parts *[]service.SplitInput // when set, Split stores the parts it got here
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

func (f fakeTxService) Split(_ context.Context, id int64, parts []service.SplitInput) (service.Transaction, error) {
	if f.err != nil {
		return service.Transaction{}, f.err
	}
	if f.parts != nil {
		*f.parts = parts
	}
	debt := int64(11)
	tx := service.Transaction{ID: id, Amount: -3_000_000}
	for _, p := range parts {
		s := service.Split{CategoryID: &debt, Amount: -p.Amount}
		if p.Note != "" {
			s.Note = &p.Note
		}
		tx.Splits = append(tx.Splits, s)
	}
	return tx, nil
}

func newTestRouter(svc TransactionService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := NewTransactionHandler(svc)
	r.POST("/transactions", h.Create)
	r.GET("/transactions", h.List)
	r.PATCH("/transactions/:id/category", h.UpdateCategory)
	r.PUT("/transactions/:id/splits", h.Split)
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
		{name: "split ok", method: http.MethodPut, path: "/transactions/7/splits",
			body:       `{"splits":[{"category":"debt","amount":1000000}]}`,
			wantStatus: http.StatusOK, wantBody: `"splits":[{"category_id":11,"amount":-1000000,"note":null}]`},
		{name: "split cleared gives []", method: http.MethodPut, path: "/transactions/7/splits",
			body: `{"splits":[]}`, wantStatus: http.StatusOK, wantBody: `"splits":[]`},
		{name: "split invalid", svcErr: service.ErrInvalidSplit, method: http.MethodPut, path: "/transactions/7/splits",
			body: `{"splits":[{"category":"debt","amount":9000000}]}`, wantStatus: http.StatusBadRequest, wantBody: "split parts"},
		{name: "split not found", svcErr: service.ErrNotFound, method: http.MethodPut, path: "/transactions/999/splits",
			body: `{"splits":[{"category":"debt","amount":1}]}`, wantStatus: http.StatusNotFound},
		{name: "split bad id", method: http.MethodPut, path: "/transactions/abc/splits",
			body: `{"splits":[]}`, wantStatus: http.StatusBadRequest},
		{name: "split broken json", method: http.MethodPut, path: "/transactions/7/splits",
			body: `{"splits":`, wantStatus: http.StatusBadRequest, wantBody: "invalid JSON body"},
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

func TestSplitSendsParts(t *testing.T) {
	var got []service.SplitInput
	r := newTestRouter(fakeTxService{parts: &got})
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/transactions/7/splits",
		strings.NewReader(`{"splits":[{"category":"debt","amount":1000000,"note":"tra no thang 11"},{"category":"shop","amount":250000}]}`))
	req.Header.Set("Content-Type", "application/json")

	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body %s", w.Code, w.Body)
	}
	want := []service.SplitInput{
		{CategoryCode: "debt", Amount: 1_000_000, Note: "tra no thang 11"},
		{CategoryCode: "shop", Amount: 250_000},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("service got %v, want %v", got, want)
	}
	if body := w.Body.String(); !strings.Contains(body, `"note":"tra no thang 11"`) || !strings.Contains(body, `"note":null`) {
		t.Errorf("body %s, want each part's note (null when empty)", body)
	}
}

func TestListIncludesEmptySplits(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/transactions", NewTransactionHandler(listOneTx{}).List)
	w := httptest.NewRecorder()

	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/transactions?month=2026-11", nil))

	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"splits":[]`) {
		t.Errorf("status %d body %s, want 200 with \"splits\":[]", w.Code, w.Body)
	}
}

// listOneTx lists one transaction that is not split.
type listOneTx struct{ fakeTxService }

func (listOneTx) ListByMonth(context.Context, time.Time) ([]service.Transaction, error) {
	return []service.Transaction{{ID: 1, Amount: -45000, Description: "CIRCLE K"}}, nil
}
