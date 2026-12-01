// Command gmail-auth signs in to Gmail once and saves the OAuth token the API
// uses to read transfer receipts. Run it on your machine, open the printed
// URL, and allow read-only access:
//
//	go run ./cmd/gmail-auth
//
// It reads GMAIL_CREDENTIALS_FILE (the OAuth client of type "Desktop app"
// downloaded from Google Cloud) and writes GMAIL_TOKEN_FILE. While the
// OAuth app is in "Testing" mode, Google expires the token after 7 days:
// run it again then.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/joho/godotenv"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	gmailapi "google.golang.org/api/gmail/v1"

	"github.com/vinhnguyenbese-dev/finance-api/internal/gmail"
)

// waitForLogin is how long the command waits for the browser to come back.
const waitForLogin = 5 * time.Minute

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load .env: %w", err)
	}
	credsFile, tokenFile := os.Getenv("GMAIL_CREDENTIALS_FILE"), os.Getenv("GMAIL_TOKEN_FILE")
	if credsFile == "" || tokenFile == "" {
		return errors.New("set GMAIL_CREDENTIALS_FILE and GMAIL_TOKEN_FILE (see .env.example)")
	}
	creds, err := os.ReadFile(credsFile)
	if err != nil {
		return fmt.Errorf("read credentials: %w", err)
	}
	cfg, err := google.ConfigFromJSON(creds, gmailapi.GmailReadonlyScope)
	if err != nil {
		return fmt.Errorf("parse credentials: %w", err)
	}

	// Google sends the browser back to a port on this machine (loopback
	// redirect, the flow Google wants for desktop apps).
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ln.Close()
	cfg.RedirectURL = "http://" + ln.Addr().String()

	state, err := randomHex()
	if err != nil {
		return err
	}
	verifier := oauth2.GenerateVerifier() // PKCE: the code is useless without it
	url := cfg.AuthCodeURL(state, oauth2.AccessTypeOffline, oauth2.SetAuthURLParam("prompt", "consent"),
		oauth2.S256ChallengeOption(verifier))
	fmt.Println("Open this URL in your browser and allow read-only access to Gmail:")
	fmt.Println(url)

	codes := make(chan string, 1)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state || q.Get("code") == "" {
			http.Error(w, "Sign-in failed or was cancelled; run gmail-auth again.", http.StatusBadRequest)
			return
		}
		fmt.Fprintln(w, "Done. You can close this tab.")
		select {
		case codes <- q.Get("code"):
		default:
		}
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), waitForLogin)
	defer cancel()
	var code string
	select {
	case code = <-codes:
	case <-ctx.Done():
		return errors.New("no sign-in within 5 minutes")
	}

	tok, err := cfg.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return fmt.Errorf("exchange code: %w", err)
	}
	if tok.RefreshToken == "" {
		return errors.New("Google returned no refresh token; remove the app's access in your Google account and run again")
	}
	if err := gmail.SaveToken(tokenFile, tok); err != nil {
		return err
	}
	fmt.Println("Token saved to", tokenFile)
	return nil
}

func randomHex() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
