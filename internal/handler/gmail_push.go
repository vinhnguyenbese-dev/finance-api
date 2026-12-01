package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// TokenValidator checks the OIDC token that Pub/Sub attaches to a push
// request: signed by Google, for audience. gmail.IDTokenValidator does it for
// real; tests pass a fake.
type TokenValidator interface {
	Validate(ctx context.Context, token, audience string) error
}

// GmailPushHandler receives Gmail change notifications from a Pub/Sub push
// subscription. It does no work in the request: a valid notification only
// calls notify, and the sync runs elsewhere.
type GmailPushHandler struct {
	validator TokenValidator
	audience  string
	notify    func()
}

// NewGmailPushHandler returns a handler that accepts tokens for audience and
// calls notify for every valid notification.
func NewGmailPushHandler(v TokenValidator, audience string, notify func()) *GmailPushHandler {
	return &GmailPushHandler{validator: v, audience: audience, notify: notify}
}

// pushEnvelope is the body Pub/Sub posts; data is base64.
type pushEnvelope struct {
	Message struct {
		Data string `json:"data"`
	} `json:"message"`
}

// gmailNotification is what Gmail publishes when the mailbox changes.
type gmailNotification struct {
	EmailAddress string `json:"emailAddress"`
	HistoryID    uint64 `json:"historyId"`
}

// Push handles POST /gmail/push. A missing or invalid token gets 403, so
// Pub/Sub retries; anything else gets 204 at once, even a body it cannot
// read, because sending it again would not make it readable.
func (h *GmailPushHandler) Push(c *gin.Context) {
	ctx := c.Request.Context()
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok || token == "" {
		c.Status(http.StatusForbidden)
		return
	}
	if err := h.validator.Validate(ctx, token, h.audience); err != nil {
		slog.WarnContext(ctx, "gmail push: token rejected", "err", err)
		c.Status(http.StatusForbidden)
		return
	}

	var env pushEnvelope
	var n gmailNotification
	if err := c.ShouldBindJSON(&env); err != nil {
		slog.WarnContext(ctx, "gmail push: body is not a Pub/Sub envelope", "err", err)
	} else if data, err := base64.StdEncoding.DecodeString(env.Message.Data); err != nil {
		slog.WarnContext(ctx, "gmail push: data is not base64", "err", err)
	} else if err := json.Unmarshal(data, &n); err != nil || n.EmailAddress == "" || n.HistoryID == 0 {
		slog.WarnContext(ctx, "gmail push: data is not a Gmail notification", "err", err)
	} else {
		h.notify()
	}
	c.Status(http.StatusNoContent)
}
