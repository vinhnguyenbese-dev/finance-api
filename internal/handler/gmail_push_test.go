package handler

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

// fakeValidator accepts only token "good" for audience "aud".
type fakeValidator struct{}

func (fakeValidator) Validate(_ context.Context, token, audience string) error {
	if token == "good" && audience == "aud" {
		return nil
	}
	return errors.New("invalid token")
}

// pushBody is a Pub/Sub push envelope whose message data is data, base64 encoded.
func pushBody(data string) string {
	return `{"message":{"data":"` + base64.StdEncoding.EncodeToString([]byte(data)) + `","messageId":"1"},"subscription":"projects/p/subscriptions/s"}`
}

func TestGmailPush(t *testing.T) {
	const valid = `{"emailAddress":"a@example.com","historyId":123}`
	tests := []struct {
		name       string
		auth       string
		body       string
		wantStatus int
		wantNotify int
	}{
		{name: "no token", auth: "", body: pushBody(valid), wantStatus: http.StatusForbidden},
		{name: "not a bearer token", auth: "Basic good", body: pushBody(valid), wantStatus: http.StatusForbidden},
		{name: "token rejected", auth: "Bearer bad", body: pushBody(valid), wantStatus: http.StatusForbidden},
		{name: "valid notification", auth: "Bearer good", body: pushBody(valid), wantStatus: http.StatusNoContent, wantNotify: 1},
		{name: "data is not a notification", auth: "Bearer good", body: pushBody(`{"x":1}`), wantStatus: http.StatusNoContent},
		{name: "data is not base64", auth: "Bearer good", body: `{"message":{"data":"%%%"}}`, wantStatus: http.StatusNoContent},
		{name: "body is not JSON", auth: "Bearer good", body: `nope`, wantStatus: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			notified := 0
			h := NewGmailPushHandler(fakeValidator{}, "aud", func() { notified++ })
			r := gin.New()
			r.Use(CrossOriginGuard()) // as in the real router: Google sends no Origin header
			r.POST("/gmail/push", h.Push)

			req := httptest.NewRequest(http.MethodPost, "/gmail/push", strings.NewReader(tt.body))
			req.Header.Set("Content-Type", "application/json")
			if tt.auth != "" {
				req.Header.Set("Authorization", tt.auth)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			if w.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", w.Code, tt.wantStatus)
			}
			if notified != tt.wantNotify {
				t.Errorf("notify called %d times, want %d", notified, tt.wantNotify)
			}
		})
	}
}
