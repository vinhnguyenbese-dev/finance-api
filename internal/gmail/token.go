package gmail

import (
	"encoding/json"
	"fmt"
	"os"

	"golang.org/x/oauth2"
)

// ReadToken reads the OAuth token cmd/gmail-auth saved.
func ReadToken(path string) (*oauth2.Token, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read gmail token (run cmd/gmail-auth first): %w", err)
	}
	var tok oauth2.Token
	if err := json.Unmarshal(b, &tok); err != nil {
		return nil, fmt.Errorf("parse gmail token %s: %w", path, err)
	}
	return &tok, nil
}

// SaveToken writes tok to path, readable only by its owner: the refresh
// token gives read access to the whole mailbox.
func SaveToken(path string, tok *oauth2.Token) error {
	b, err := json.MarshalIndent(tok, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("save gmail token: %w", err)
	}
	return nil
}
