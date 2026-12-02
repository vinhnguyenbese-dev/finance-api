package handler

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// UserIDKey is the gin context key under which the auth middlewares store
// the signed-in user's id (int64).
const UserIDKey = "user_id"

// The web pages keep both tokens in HttpOnly cookies, sent only to /ui.
// The JSON API never reads cookies: it takes the access token from the
// Authorization header, so a cookie cannot authorize an API call.
const (
	accessCookie  = "fa_access"
	refreshCookie = "fa_refresh"
	cookiePath    = "/ui"
)

// Authenticator is what the auth routes and middlewares need.
// *service.AuthService satisfies it.
type Authenticator interface {
	Login(ctx context.Context, username, password string) (service.Tokens, error)
	Refresh(ctx context.Context, refreshToken string) (service.Tokens, error)
	Logout(ctx context.Context, refreshToken string) error
	VerifyAccess(token string) (int64, error)
}

// AuthHandler serves /auth/* (JSON), the /ui login and logout forms, and the
// two middlewares that guard the JSON API and the web pages.
type AuthHandler struct {
	auth Authenticator
	now  func() time.Time
}

// NewAuthHandler returns an AuthHandler backed by auth.
func NewAuthHandler(auth Authenticator) *AuthHandler {
	return &AuthHandler{auth: auth, now: time.Now}
}

type loginRequest struct {
	Username string `json:"username" binding:"required" example:"vinh"`
	Password string `json:"password" binding:"required" example:"correct horse battery"`
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" binding:"required"`
}

type tokenResponse struct {
	AccessToken      string `json:"access_token"`
	TokenType        string `json:"token_type" example:"Bearer"`
	ExpiresIn        int64  `json:"expires_in" example:"900"` // seconds
	RefreshToken     string `json:"refresh_token"`
	RefreshExpiresIn int64  `json:"refresh_expires_in" example:"2592000"` // seconds
}

func (h *AuthHandler) tokenResponse(t service.Tokens) tokenResponse {
	now := h.now()
	return tokenResponse{
		AccessToken: t.AccessToken, TokenType: "Bearer", ExpiresIn: secondsUntil(t.AccessExpiresAt, now),
		RefreshToken: t.RefreshToken, RefreshExpiresIn: secondsUntil(t.RefreshExpiresAt, now),
	}
}

func secondsUntil(t, now time.Time) int64 { return int64(t.Sub(now).Round(time.Second) / time.Second) }

// Login handles POST /auth/login.
//
// @Summary      Sign in
// @Description  Returns a JWT access token (send it as "Authorization: Bearer <token>") and a refresh token. The access token lasts 15 minutes by default; trade the refresh token for a new pair at /auth/refresh.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      loginRequest  true  "Username and password"
// @Success      200   {object}  tokenResponse
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Router       /auth/login [post]
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "body must be JSON with username and password")
		return
	}
	t, err := h.auth.Login(c.Request.Context(), req.Username, req.Password)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.tokenResponse(t))
}

// Refresh handles POST /auth/refresh.
//
// @Summary      Get new tokens
// @Description  Trades a refresh token for a new access token and a new refresh token. The old refresh token stops working; using it again signs out every session.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      refreshRequest  true  "Refresh token"
// @Success      200   {object}  tokenResponse
// @Failure      400   {object}  errorResponse
// @Failure      401   {object}  errorResponse
// @Router       /auth/refresh [post]
func (h *AuthHandler) Refresh(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "body must be JSON with refresh_token")
		return
	}
	t, err := h.auth.Refresh(c.Request.Context(), req.RefreshToken)
	if err != nil {
		writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, h.tokenResponse(t))
}

// Logout handles POST /auth/logout.
//
// @Summary      Sign out
// @Description  Revokes the refresh token. The access token still works until it expires.
// @Tags         auth
// @Accept       json
// @Param        body  body  refreshRequest  true  "Refresh token"
// @Success      204
// @Failure      400   {object}  errorResponse
// @Router       /auth/logout [post]
func (h *AuthHandler) Logout(c *gin.Context) {
	var req refreshRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "body must be JSON with refresh_token")
		return
	}
	if err := h.auth.Logout(c.Request.Context(), req.RefreshToken); err != nil {
		writeError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// RequireAuth guards the JSON API: a request needs a valid access token in
// "Authorization: Bearer <token>", or it gets 401.
func (h *AuthHandler) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		scheme, token, ok := strings.Cut(c.GetHeader("Authorization"), " ")
		if ok && strings.EqualFold(scheme, "Bearer") {
			if id, err := h.auth.VerifyAccess(strings.TrimSpace(token)); err == nil {
				c.Set(UserIDKey, id)
				c.Next()
				return
			}
		}
		c.Header("WWW-Authenticate", `Bearer realm="finance-api"`)
		c.AbortWithStatusJSON(http.StatusUnauthorized, errorResponse{Error: "missing or invalid access token"})
	}
}

// RequireWebAuth guards the web pages. A valid access cookie lets the
// request through. Without one (it lasts 15 minutes), the refresh cookie
// gets a new pair on the same response, so the user stays signed in for as
// long as the refresh token lasts. Otherwise: the login page, then back.
func (h *AuthHandler) RequireWebAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		if token, err := c.Cookie(accessCookie); err == nil {
			if id, err := h.auth.VerifyAccess(token); err == nil {
				c.Set(UserIDKey, id)
				c.Next()
				return
			}
		}
		if raw, err := c.Cookie(refreshCookie); err == nil {
			t, err := h.auth.Refresh(c.Request.Context(), raw)
			if err == nil {
				h.setCookies(c, t)
				if id, err := h.auth.VerifyAccess(t.AccessToken); err == nil {
					c.Set(UserIDKey, id)
					c.Next()
					return
				}
			} else if !errors.Is(err, service.ErrInvalidToken) {
				// The database is down, not the session: keep the cookies.
				slog.ErrorContext(c.Request.Context(), "refresh session", "err", err)
				c.AbortWithStatus(http.StatusServiceUnavailable)
				return
			}
		}
		clearCookies(c)
		next := ""
		if c.Request.Method == http.MethodGet {
			next = c.Request.URL.RequestURI()
		}
		c.Redirect(http.StatusSeeOther, loginURL(next))
		c.Abort()
	}
}

// LoginPage handles GET /ui/login.
func (h *AuthHandler) LoginPage(c *gin.Context) {
	data := pageData{Login: loginForm{Next: safeNext(c.Query("next"))}}
	if c.Query("out") != "" {
		data.Notice = notice{Text: "Đã đăng xuất."}
	}
	renderLogin(c, http.StatusOK, data)
}

// LoginForm handles POST /ui/login: on success it sets the cookies and goes
// back to the page that asked for a login (post/redirect/get).
func (h *AuthHandler) LoginForm(c *gin.Context) {
	form := loginForm{Username: strings.TrimSpace(c.PostForm("username")), Next: safeNext(c.PostForm("next"))}
	t, err := h.auth.Login(c.Request.Context(), form.Username, c.PostForm("password"))
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		renderLogin(c, http.StatusUnauthorized, pageData{Login: form, Notice: notice{Text: "Sai tên đăng nhập hoặc mật khẩu.", Error: true}})
		return
	case err != nil:
		status, msg := webError(c, err)
		renderLogin(c, status, pageData{Login: form, Notice: notice{Text: "Không đăng nhập được. " + msg, Error: true}})
		return
	}
	h.setCookies(c, t)
	c.Redirect(http.StatusSeeOther, form.Next)
}

// LogoutForm handles POST /ui/logout: it revokes the refresh token and
// clears both cookies.
func (h *AuthHandler) LogoutForm(c *gin.Context) {
	if raw, err := c.Cookie(refreshCookie); err == nil {
		if err := h.auth.Logout(c.Request.Context(), raw); err != nil {
			slog.ErrorContext(c.Request.Context(), "logout", "err", err)
		}
	}
	clearCookies(c)
	c.Redirect(http.StatusSeeOther, pagePaths[pageLogin]+"?out=1")
}

// loginForm is what the login page shows: the name typed (kept after a
// wrong password) and the page to go back to.
type loginForm struct {
	Username string
	Next     string
}

// safeNext keeps the page to return to only when it is one of this site's
// /ui pages, so the login form cannot send anyone to another site.
func safeNext(next string) string {
	u, err := url.Parse(next)
	if err != nil || next == "" || u.IsAbs() || u.Host != "" || strings.ContainsAny(next, `\`) ||
		!(u.Path == "/ui" || strings.HasPrefix(u.Path, "/ui/")) || strings.HasPrefix(u.Path, pagePaths[pageLogin]) {
		return pagePaths[pageOverview]
	}
	return next
}

func loginURL(next string) string {
	if next = safeNext(next); next == pagePaths[pageOverview] {
		return pagePaths[pageLogin]
	}
	return pagePaths[pageLogin] + "?next=" + url.QueryEscape(next)
}

// setCookies stores both tokens for the web pages. They are HttpOnly (no
// script can read them) and SameSite=Lax; CrossOriginGuard already rejects
// cross-site form posts. Secure when the request came over HTTPS, also
// behind a proxy that terminates TLS (ngrok, Cloud Run).
func (h *AuthHandler) setCookies(c *gin.Context, t service.Tokens) {
	now := h.now()
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https")
	for name, v := range map[string]struct {
		value string
		until time.Time
	}{accessCookie: {t.AccessToken, t.AccessExpiresAt}, refreshCookie: {t.RefreshToken, t.RefreshExpiresAt}} {
		http.SetCookie(c.Writer, &http.Cookie{
			Name: name, Value: v.value, Path: cookiePath, MaxAge: int(secondsUntil(v.until, now)),
			HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
		})
	}
}

func clearCookies(c *gin.Context) {
	for _, name := range []string{accessCookie, refreshCookie} {
		http.SetCookie(c.Writer, &http.Cookie{Name: name, Path: cookiePath, MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
}

// renderLogin writes the login page: the shared layout without the sidebar.
func renderLogin(c *gin.Context, status int, data pageData) {
	data.Page, data.Path = pageLogin, pagePaths[pageLogin]
	var buf bytes.Buffer
	if err := pageTemplates[pageLogin].Execute(&buf, data); err != nil {
		slog.ErrorContext(c.Request.Context(), "render page", "page", pageLogin, "err", err)
		c.String(http.StatusInternalServerError, "internal error")
		return
	}
	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}
