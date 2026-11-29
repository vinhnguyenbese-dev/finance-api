package categorizer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeOllama starts an HTTP server that answers /api/chat with handler.
func fakeOllama(t *testing.T, handler http.HandlerFunc) *OllamaCategorizer {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(func() {
		// Close the server side of open connections first, so a handler still
		// waiting on r.Context() returns and srv.Close does not block.
		srv.CloseClientConnections()
		srv.Close()
	})
	return NewOllamaCategorizer(OllamaConfig{
		BaseURL: srv.URL, Model: "test", Timeout: 200 * time.Millisecond, MinConfidence: 70,
	}, DefaultOptions)
}

// reply writes an Ollama /api/chat response whose message content is content.
func reply(w http.ResponseWriter, content string) {
	_ = json.NewEncoder(w).Encode(map[string]any{
		"model":   "test",
		"message": map[string]string{"role": "assistant", "content": content},
		"done":    true,
	})
}

func TestOllamaCategorizer(t *testing.T) {
	tests := []struct {
		name     string
		handler  http.HandlerFunc
		wantCode string
		wantConf int
		wantErr  bool
	}{
		{
			name:     "valid answer",
			handler:  func(w http.ResponseWriter, _ *http.Request) { reply(w, `{"category":"food","confidence":91}`) },
			wantCode: "food", wantConf: 91,
		},
		{
			name: "slow server times out",
			handler: func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-time.After(500 * time.Millisecond): // longer than the 200ms timeout
				case <-r.Context().Done():
				}
				reply(w, `{"category":"food","confidence":91}`)
			},
			wantErr: true,
		},
		{
			name:    "broken JSON from model",
			handler: func(w http.ResponseWriter, _ *http.Request) { reply(w, `food, I think`) },
			wantErr: true,
		},
		{
			name:    "server error",
			handler: func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "model not found", http.StatusNotFound) },
			wantErr: true,
		},
		{
			name:     "low confidence is not assigned but reported",
			handler:  func(w http.ResponseWriter, _ *http.Request) { reply(w, `{"category":"shop","confidence":40}`) },
			wantCode: "", wantConf: 40,
		},
		{
			name:     "category outside the list",
			handler:  func(w http.ResponseWriter, _ *http.Request) { reply(w, `{"category":"crypto","confidence":99}`) },
			wantCode: "", wantConf: 99,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := fakeOllama(t, tt.handler)
			start := time.Now()

			got, err := o.Categorize(context.Background(), Input{Description: "HIGHLANDS COFFEE"})

			if time.Since(start) > time.Second {
				t.Errorf("took %v, timeout not applied", time.Since(start))
			}
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.Code != tt.wantCode || got.Confidence != tt.wantConf || got.By != ByAI {
				t.Errorf("got %+v, want code %q confidence %d by ai", got, tt.wantCode, tt.wantConf)
			}
		})
	}
}

func TestOllamaTimeoutIsReportedAsDeadline(t *testing.T) {
	o := fakeOllama(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond): // longer than the 200ms timeout
		case <-r.Context().Done():
		}
	})
	_, err := o.Categorize(context.Background(), Input{Description: "x"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want context.DeadlineExceeded", err)
	}
}

func TestOllamaSendsOnlyMaskedDescription(t *testing.T) {
	var sent string
	o := fakeOllama(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent = string(b)
		reply(w, `{"category":"transfer","confidence":90}`)
	})

	_, err := o.Categorize(context.Background(), Input{
		Description:  "Chuyen tien toi 0123456789 NGUYEN VAN A",
		Counterparty: "NGUYEN VAN A",
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sent, "0123456789") {
		t.Errorf("account number leaked to the model: %s", sent)
	}
	if !strings.Contains(sent, "Chuyen tien toi *** NGUYEN VAN A") {
		t.Errorf("masked description missing from request: %s", sent)
	}
}

func TestOllamaDownFallsBackInChain(t *testing.T) {
	// Nothing listens on this port: like Ollama being switched off.
	o := NewOllamaCategorizer(OllamaConfig{BaseURL: "http://127.0.0.1:1", Model: "x", Timeout: time.Second, MinConfidence: 70}, DefaultOptions)
	got, err := Chain{NewKeywordCategorizer(DefaultKeywords), o}.Categorize(context.Background(), Input{Description: "???"})
	if err != nil || got.Found() {
		t.Fatalf("got %+v, %v; want no category and no error", got, err)
	}
}
