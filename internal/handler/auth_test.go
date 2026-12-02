package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// fakeAuth accepts vinh / correct horse, the access token "a1" and the
// refresh token "r1"; a refresh hands out "a2" and "r2".
type fakeAuth struct {
	loggedOut *string
}

var fakeNow = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

func fakeTokens(access, refresh string) service.Tokens {
	return service.Tokens{AccessToken: access, AccessExpiresAt: fakeNow.Add(15 * time.Minute),
		RefreshToken: refresh, RefreshExpiresAt: fakeNow.Add(30 * 24 * time.Hour)}
}

func (fakeAuth) Login(_ context.Context, username, password string) (service.Tokens, error) {
	if username == "vinh" && password == "correct horse" {
		return fakeTokens("a1", "r1"), nil
	}
	return service.Tokens{}, service.ErrInvalidCredentials
}

func (fakeAuth) Refresh(_ context.Context, refresh string) (service.Tokens, error) {
	if refresh == "r1" {
		return fakeTokens("a2", "r2"), nil
	}
	return service.Tokens{}, service.ErrInvalidToken
}

func (f fakeAuth) Logout(_ context.Context, refresh string) error {
	if f.loggedOut != nil {
		*f.loggedOut = refresh
	}
	return nil
}

func (fakeAuth) VerifyAccess(token string) (int64, error) {
	if token == "a1" || token == "a2" {
		return 7, nil
	}
	return 0, service.ErrInvalidToken
}

// newAuthRouter mounts the auth routes and two protected routes that echo
// the user id the middleware found.
func newAuthRouter(a Authenticator) *gin.Engine {
	gin.SetMode(gin.TestMode)
	h := NewAuthHandler(a)
	h.now = func() time.Time { return fakeNow }
	r := gin.New()
	r.POST("/auth/login", h.Login)
	r.POST("/auth/refresh", h.Refresh)
	r.POST("/auth/logout", h.Logout)
	r.GET("/ui/login", h.LoginPage)
	r.POST("/ui/login", h.LoginForm)
	r.POST("/ui/logout", h.LogoutForm)
	echo := func(c *gin.Context) { c.String(http.StatusOK, "user %d", c.GetInt64(UserIDKey)) }
	r.GET("/api", h.RequireAuth(), echo)
	ui := r.Group("/ui", h.RequireWebAuth())
	ui.GET("", echo)
	return r
}

func serve(r *gin.Engine, req *http.Request) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func jsonReq(method, path, body string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func formReq(path string, form url.Values) *http.Request {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return req
}

func cookieNamed(w *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestAuthJSON(t *testing.T) {
	r := newAuthRouter(fakeAuth{})

	w := serve(r, jsonReq(http.MethodPost, "/auth/login", `{"username":"vinh","password":"correct horse"}`))
	var got tokenResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != http.StatusOK || err != nil {
		t.Fatalf("login = %d %s", w.Code, w.Body)
	}
	if got.AccessToken != "a1" || got.TokenType != "Bearer" || got.ExpiresIn != 900 ||
		got.RefreshToken != "r1" || got.RefreshExpiresIn != 30*24*3600 {
		t.Errorf("login body = %+v", got)
	}

	tests := []struct {
		name string
		req  *http.Request
		want int
	}{
		{"wrong password", jsonReq(http.MethodPost, "/auth/login", `{"username":"vinh","password":"nope"}`), http.StatusUnauthorized},
		{"missing password", jsonReq(http.MethodPost, "/auth/login", `{"username":"vinh"}`), http.StatusBadRequest},
		{"refresh", jsonReq(http.MethodPost, "/auth/refresh", `{"refresh_token":"r1"}`), http.StatusOK},
		{"refresh bad token", jsonReq(http.MethodPost, "/auth/refresh", `{"refresh_token":"x"}`), http.StatusUnauthorized},
		{"logout", jsonReq(http.MethodPost, "/auth/logout", `{"refresh_token":"r1"}`), http.StatusNoContent},
	}
	for _, tt := range tests {
		if w := serve(r, tt.req); w.Code != tt.want {
			t.Errorf("%s: status = %d, want %d (%s)", tt.name, w.Code, tt.want, w.Body)
		}
	}
}

func TestRequireAuth(t *testing.T) {
	r := newAuthRouter(fakeAuth{})
	for header, want := range map[string]int{
		"":            http.StatusUnauthorized,
		"Bearer nope": http.StatusUnauthorized,
		"Basic a1":    http.StatusUnauthorized,
		"Bearer a1":   http.StatusOK,
		"bearer a1":   http.StatusOK, // the scheme is case-insensitive
	} {
		req := httptest.NewRequest(http.MethodGet, "/api", nil)
		if header != "" {
			req.Header.Set("Authorization", header)
		}
		w := serve(r, req)
		if w.Code != want {
			t.Errorf("%q: status = %d, want %d", header, w.Code, want)
		}
		if want == http.StatusUnauthorized && !strings.HasPrefix(w.Header().Get("WWW-Authenticate"), "Bearer") {
			t.Errorf("%q: no WWW-Authenticate: Bearer header", header)
		}
		if want == http.StatusOK && w.Body.String() != "user 7" {
			t.Errorf("%q: body = %q, want the user id from the token", header, w.Body)
		}
	}
}

func TestRequireWebAuth(t *testing.T) {
	r := newAuthRouter(fakeAuth{})
	get := func(cookies ...*http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/ui?month=2026-11", nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		return serve(r, req)
	}

	w := get()
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/ui/login?next=%2Fui%3Fmonth%3D2026-11" {
		t.Errorf("no cookie: %d to %q, want 303 to the login page with next", w.Code, w.Header().Get("Location"))
	}

	if w := get(&http.Cookie{Name: accessCookie, Value: "a1"}); w.Code != http.StatusOK || w.Body.String() != "user 7" {
		t.Errorf("access cookie: %d %s", w.Code, w.Body)
	}

	// The access cookie has expired (the browser dropped it): the refresh
	// cookie gets a new pair, set on the same response.
	w = get(&http.Cookie{Name: refreshCookie, Value: "r1"})
	if w.Code != http.StatusOK {
		t.Fatalf("refresh cookie: %d %s", w.Code, w.Body)
	}
	if a, rf := cookieNamed(w, accessCookie), cookieNamed(w, refreshCookie); a == nil || a.Value != "a2" || rf == nil || rf.Value != "r2" {
		t.Errorf("new cookies = %v, %v; want a2 and r2", a, rf)
	}

	w = get(&http.Cookie{Name: accessCookie, Value: "bad"}, &http.Cookie{Name: refreshCookie, Value: "revoked"})
	if w.Code != http.StatusSeeOther {
		t.Errorf("bad cookies: status = %d, want 303 to login", w.Code)
	}
	if c := cookieNamed(w, refreshCookie); c == nil || c.MaxAge >= 0 {
		t.Errorf("bad cookies are not cleared: %v", c)
	}
}

func TestLoginForm(t *testing.T) {
	r := newAuthRouter(fakeAuth{})

	w := serve(r, httptest.NewRequest(http.MethodGet, "/ui/login?next=%2Fui%2Ftransactions", nil))
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, `action="/ui/login"`) ||
		!strings.Contains(body, `name="next" value="/ui/transactions"`) || strings.Contains(body, `class="nav"`) {
		t.Errorf("login page = %d, want the form with next and no sidebar\n%s", w.Code, body)
	}

	w = serve(r, formReq("/ui/login", url.Values{"username": {"vinh"}, "password": {"nope"}}))
	if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), "Sai tên đăng nhập hoặc mật khẩu.") ||
		!strings.Contains(w.Body.String(), `value="vinh"`) {
		t.Errorf("wrong password: %d, want 401 with the message and the name kept", w.Code)
	}

	w = serve(r, formReq("/ui/login", url.Values{"username": {"vinh"}, "password": {"correct horse"}, "next": {"/ui/transactions?month=2026-11"}}))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/ui/transactions?month=2026-11" {
		t.Errorf("login: %d to %q, want 303 to next", w.Code, w.Header().Get("Location"))
	}
	a := cookieNamed(w, accessCookie)
	if a == nil || a.Value != "a1" || !a.HttpOnly || a.SameSite != http.SameSiteLaxMode || a.Path != "/ui" || a.MaxAge != 900 {
		t.Errorf("access cookie = %+v", a)
	}
	if rf := cookieNamed(w, refreshCookie); rf == nil || rf.Value != "r1" || !rf.HttpOnly {
		t.Errorf("refresh cookie = %+v", rf)
	}

	// next must stay on this site's /ui pages.
	for _, next := range []string{"https://evil.example", "//evil.example", "/\\evil.example", "/swagger/index.html", "/ui/login"} {
		w := serve(r, formReq("/ui/login", url.Values{"username": {"vinh"}, "password": {"correct horse"}, "next": {next}}))
		if loc := w.Header().Get("Location"); loc != "/ui" {
			t.Errorf("next %q: redirect to %q, want /ui", next, loc)
		}
	}

	// Behind HTTPS (ngrok, Cloud Run) the cookies are Secure.
	req := formReq("/ui/login", url.Values{"username": {"vinh"}, "password": {"correct horse"}})
	req.Header.Set("X-Forwarded-Proto", "https")
	if c := cookieNamed(serve(r, req), accessCookie); c == nil || !c.Secure {
		t.Errorf("https access cookie = %+v, want Secure", c)
	}
}

func TestLogoutForm(t *testing.T) {
	var revoked string
	r := newAuthRouter(fakeAuth{loggedOut: &revoked})
	req := formReq("/ui/logout", nil)
	req.AddCookie(&http.Cookie{Name: refreshCookie, Value: "r1"})
	w := serve(r, req)
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/ui/login") {
		t.Errorf("logout: %d to %q", w.Code, w.Header().Get("Location"))
	}
	if revoked != "r1" {
		t.Errorf("revoked %q, want the refresh cookie r1", revoked)
	}
	if a := cookieNamed(w, accessCookie); a == nil || a.MaxAge >= 0 {
		t.Errorf("access cookie not cleared: %v", a)
	}
}
