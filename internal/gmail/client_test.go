package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/oauth2"
	"google.golang.org/api/option"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// fakeGmail answers the few Gmail API calls the client makes.
func fakeGmail(t *testing.T) *httptest.Server {
	t.Helper()
	writeJSON := func(w http.ResponseWriter, v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	notFound := func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":{"code":404,"message":"Requested entity was not found."}}`))
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /gmail/v1/users/me/profile", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"emailAddress": "me@example.com", "historyId": "500"})
	})
	mux.HandleFunc("GET /gmail/v1/users/me/history", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("historyTypes") != "messageAdded" || q.Get("labelId") != "INBOX" {
			t.Errorf("history query = %v", q)
		}
		switch {
		case q.Get("startHistoryId") == "1":
			notFound(w)
		case q.Get("pageToken") == "":
			writeJSON(w, map[string]any{"historyId": "140", "nextPageToken": "p2", "history": []any{
				map[string]any{"messagesAdded": []any{map[string]any{"message": map[string]any{"id": "m1"}}}},
			}})
		default:
			writeJSON(w, map[string]any{"historyId": "150", "history": []any{
				map[string]any{"messagesAdded": []any{
					map[string]any{"message": map[string]any{"id": "m2"}},
					map[string]any{"message": map[string]any{"id": "m1"}}, // listed twice
				}},
			}})
		}
	})
	mux.HandleFunc("GET /gmail/v1/users/me/messages", func(w http.ResponseWriter, r *http.Request) {
		if got := r.URL.Query().Get("q"); got != "from:receipts@bank.example newer_than:3d" {
			t.Errorf("q = %q", got)
		}
		if r.URL.Query().Get("pageToken") == "" {
			writeJSON(w, map[string]any{"nextPageToken": "n2", "messages": []any{map[string]any{"id": "s1"}, map[string]any{"id": "s2"}}})
			return
		}
		writeJSON(w, map[string]any{"messages": []any{map[string]any{"id": "s3"}}})
	})
	mux.HandleFunc("GET /gmail/v1/users/me/messages/{id}", func(w http.ResponseWriter, r *http.Request) {
		if f := r.URL.Query().Get("format"); f != "full" {
			t.Errorf("format = %q, want full", f)
		}
		switch r.PathValue("id") {
		case "multipart":
			writeJSON(w, map[string]any{"id": "multipart", "payload": map[string]any{
				"mimeType": "multipart/alternative",
				"headers":  []any{map[string]any{"name": "From", "value": "VCBDigibank <Receipts@Bank.Example>"}},
				"parts": []any{
					map[string]any{"mimeType": "text/plain", "body": map[string]any{"data": base64.URLEncoding.EncodeToString([]byte("plain"))}},
					map[string]any{"mimeType": "text/html", "body": map[string]any{"data": base64.URLEncoding.EncodeToString([]byte("<p>Biên lai chuyển tiền</p>"))}},
				},
			}})
		case "single":
			writeJSON(w, map[string]any{"id": "single", "payload": map[string]any{
				"mimeType": "text/html",
				"headers":  []any{map[string]any{"name": "from", "value": "receipts@bank.example"}},
				"body":     map[string]any{"data": base64.RawURLEncoding.EncodeToString([]byte("<b>x</b>"))},
			}})
		default:
			notFound(w)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func testClient(t *testing.T) *Client {
	t.Helper()
	srv := fakeGmail(t)
	c, err := newClient(context.Background(), option.WithEndpoint(srv.URL+"/"), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestClientProfile(t *testing.T) {
	address, id, err := testClient(t).Profile(context.Background())
	if err != nil || address != "me@example.com" || id != 500 {
		t.Fatalf("Profile = %q, %d, %v; want me@example.com, 500", address, id, err)
	}
}

func TestClientSearchReadsEveryPage(t *testing.T) {
	ids, err := testClient(t).Search(context.Background(), "from:receipts@bank.example newer_than:3d")
	if err != nil || !slices.Equal(ids, []string{"s1", "s2", "s3"}) {
		t.Fatalf("Search = %v, %v; want [s1 s2 s3]", ids, err)
	}
}

func TestClientAddedSince(t *testing.T) {
	c := testClient(t)
	ids, latest, err := c.AddedSince(context.Background(), 100)
	if err != nil || !slices.Equal(ids, []string{"m1", "m2"}) || latest != 150 {
		t.Fatalf("AddedSince = %v, %d, %v; want [m1 m2], 150", ids, latest, err)
	}

	_, _, err = c.AddedSince(context.Background(), 1)
	if !errors.Is(err, service.ErrHistoryExpired) {
		t.Errorf("too old: err = %v, want ErrHistoryExpired", err)
	}
}

func TestClientGet(t *testing.T) {
	c := testClient(t)
	tests := []struct {
		id   string
		want service.Mail
	}{
		{id: "multipart", want: service.Mail{ID: "multipart", From: "receipts@bank.example", HTML: "<p>Biên lai chuyển tiền</p>"}},
		{id: "single", want: service.Mail{ID: "single", From: "receipts@bank.example", HTML: "<b>x</b>"}},
	}
	for _, tt := range tests {
		t.Run(tt.id, func(t *testing.T) {
			got, err := c.Get(context.Background(), tt.id)
			if err != nil || got != tt.want {
				t.Errorf("Get = %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}

	if _, err := c.Get(context.Background(), "gone"); !errors.Is(err, service.ErrMailGone) {
		t.Errorf("deleted mail: err = %v, want ErrMailGone", err)
	}
}

func TestClientWatch(t *testing.T) {
	var got map[string]any
	mux := http.NewServeMux()
	mux.HandleFunc("POST /gmail/v1/users/me/watch", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"historyId":"600","expiration":"1765000000000"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c, err := newClient(context.Background(), option.WithEndpoint(srv.URL+"/"), option.WithHTTPClient(srv.Client()))
	if err != nil {
		t.Fatal(err)
	}

	id, exp, err := c.Watch(context.Background(), "projects/p/topics/t")
	if err != nil || id != 600 || !exp.Equal(time.UnixMilli(1765000000000)) {
		t.Fatalf("Watch = %d, %v, %v; want 600 and the expiration", id, exp, err)
	}
	labels, _ := got["labelIds"].([]any)
	if got["topicName"] != "projects/p/topics/t" || len(labels) != 1 || labels[0] != "INBOX" || got["labelFilterBehavior"] != "include" {
		t.Errorf("watch request = %v", got)
	}
}

func TestTokenFileRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "token.json")
	want := &oauth2.Token{AccessToken: "a", RefreshToken: "r", TokenType: "Bearer", Expiry: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)}
	if err := SaveToken(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadToken(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.AccessToken != "a" || got.RefreshToken != "r" || !got.Expiry.Equal(want.Expiry) {
		t.Errorf("ReadToken = %+v, want %+v", got, want)
	}
	if _, err := ReadToken(filepath.Join(t.TempDir(), "missing.json")); err == nil {
		t.Error("missing token file: want an error")
	}
}
