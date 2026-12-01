package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vinhnguyenbese-dev/finance-api/internal/handler"
)

type rejectAll struct{}

func (rejectAll) Validate(context.Context, string, string) error { return context.Canceled }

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
			r := newRouter(nil, nil, nil, nil, nil, tt.push)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/gmail/push", nil))
			if w.Code != tt.want {
				t.Errorf("status = %d, want %d", w.Code, tt.want)
			}
		})
	}
}
