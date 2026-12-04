package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

type rejectAll struct{}

func (rejectAll) Validate(context.Context, string, string) error { return context.Canceled }

// noLogin is an Authenticator that accepts nothing.
type noLogin struct{}

func (noLogin) Login(context.Context, string, string) (service.Tokens, error) {
	return service.Tokens{}, service.ErrInvalidCredentials
}
func (noLogin) Refresh(context.Context, string) (service.Tokens, error) {
	return service.Tokens{}, service.ErrInvalidToken
}
func (noLogin) Logout(context.Context, string) error { return nil }
func (noLogin) VerifyAccess(string) (int64, error)   { return 0, service.ErrInvalidToken }

func newTestRouter(push *handler.GmailPushHandler) http.Handler {
	return newRouter(nil, nil, nil, nil, nil, push, handler.NewAuthHandler(noLogin{}))
}

// The push route exists only when push is configured.
func TestRouterGmailPushRoute(t *testing.T) {
	tests := []struct {
		name string
		push *handler.GmailPushHandler
		want int
	}{
		{name: "push off", push: nil, want: http.StatusNotFound},
		{name: "push on", push: handler.NewGmailPushHandler(rejectAll{}, "aud", func() {}), want: http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			newTestRouter(tt.push).ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/gmail/push", nil))
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}

// Every API route and web page needs a token; the sign-in routes do not.
// The handlers are nil: a request that got past the middleware would panic.
func TestRouterNeedsLogin(t *testing.T) {
	r := newTestRouter(nil)
	for _, rt := range []struct{ method, path string }{
		{http.MethodGet, "/categories"},
		{http.MethodGet, "/transactions?month=2026-11"},
		{http.MethodPost, "/transactions"},
		{http.MethodPatch, "/transactions/1/category"},
		{http.MethodPost, "/imports"},
		{http.MethodGet, "/stats/monthly?from=2026-01&to=2026-11"},
		{http.MethodGet, "/stats/categories?month=2026-11"},
		{http.MethodGet, "/stats/income-split?month=2026-11"},
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(rt.method, rt.path, nil))
		if w.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: status = %d, want 401", rt.method, rt.path, w.Code)
		}
	}
	for _, path := range []string{"/ui", "/ui/transactions", "/ui/import"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/ui/login") {
			t.Errorf("GET %s: %d to %q, want 303 to the login page", path, w.Code, w.Header().Get("Location"))
		}
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/ui/login", nil))
	if w.Code != http.StatusOK {
		t.Errorf("GET /ui/login: status = %d, want 200", w.Code)
	}
	w = httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"username":"a","password":"b"}`)))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("POST /auth/login: status = %d, want 401 from the service, not the middleware", w.Code)
	}
}

// No page may be shown inside another site's frame (clickjacking): every
// response says so, the login page, redirects and rejected requests too.
func TestRouterForbidsFraming(t *testing.T) {
	r := newTestRouter(nil)
	crossSite := httptest.NewRequest(http.MethodPost, "/ui/login", nil)
	crossSite.Header.Set("Sec-Fetch-Site", "cross-site")
	for _, tt := range []struct {
		name string
		req  *http.Request
		code int
	}{
		{"login page", httptest.NewRequest(http.MethodGet, "/ui/login", nil), http.StatusOK},
		{"redirect to login", httptest.NewRequest(http.MethodGet, "/ui", nil), http.StatusSeeOther},
		{"cross-site post", crossSite, http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r.ServeHTTP(w, tt.req)
			if w.Code != tt.code {
				t.Fatalf("status = %d, want %d", w.Code, tt.code)
			}
			if got := w.Header().Get("Content-Security-Policy"); got != "frame-ancestors 'none'" {
				t.Errorf("Content-Security-Policy = %q, want frame-ancestors 'none'", got)
			}
			if got := w.Header().Get("X-Frame-Options"); got != "DENY" {
				t.Errorf("X-Frame-Options = %q, want DENY", got)
			}
		})
	}
}
