package gmail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"time"

	"golang.org/x/oauth2/google"
	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/googleapi"
	"google.golang.org/api/option"

	"github.com/vinhnguyenbese-dev/finance-api/internal/service"
)

// me is the Gmail API's name for the signed-in user's own mailbox.
const me = "me"

// Client reads one Gmail mailbox with the read-only scope. It implements
// service.Mailbox.
type Client struct {
	api *gmailapi.Service
}

var _ service.Mailbox = (*Client)(nil)

// New returns a Client signed in with the OAuth client in credentialsFile
// (downloaded from Google Cloud) and the token saved by cmd/gmail-auth. The
// access token is refreshed in memory when it expires.
func New(ctx context.Context, credentialsFile, tokenFile string) (*Client, error) {
	creds, err := os.ReadFile(credentialsFile)
	if err != nil {
		return nil, fmt.Errorf("read gmail credentials: %w", err)
	}
	cfg, err := google.ConfigFromJSON(creds, gmailapi.GmailReadonlyScope)
	if err != nil {
		return nil, fmt.Errorf("parse gmail credentials: %w", err)
	}
	tok, err := ReadToken(tokenFile)
	if err != nil {
		return nil, err
	}
	return newClient(ctx, option.WithTokenSource(cfg.TokenSource(ctx, tok)))
}

// newClient builds the API client; tests point it at a fake server.
func newClient(ctx context.Context, opts ...option.ClientOption) (*Client, error) {
	api, err := gmailapi.NewService(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("gmail client: %w", err)
	}
	return &Client{api: api}, nil
}

// Profile returns the mailbox address and its current history id.
func (c *Client) Profile(ctx context.Context) (string, uint64, error) {
	p, err := c.api.Users.GetProfile(me).Context(ctx).Do()
	if err != nil {
		return "", 0, err
	}
	return p.EmailAddress, p.HistoryId, nil
}

// Search returns the ids of every mail matching query, page after page.
func (c *Client) Search(ctx context.Context, query string) ([]string, error) {
	var ids []string
	err := c.api.Users.Messages.List(me).Q(query).Pages(ctx, func(r *gmailapi.ListMessagesResponse) error {
		for _, m := range r.Messages {
			ids = append(ids, m.Id)
		}
		return nil
	})
	return ids, err
}

// AddedSince returns the ids of mails added to the inbox after historyID,
// each once, in order, and the history id to resume from next time.
func (c *Client) AddedSince(ctx context.Context, historyID uint64) ([]string, uint64, error) {
	var (
		ids    []string
		seen   = map[string]bool{}
		latest uint64
	)
	call := c.api.Users.History.List(me).StartHistoryId(historyID).HistoryTypes("messageAdded").LabelId("INBOX")
	err := call.Pages(ctx, func(r *gmailapi.ListHistoryResponse) error {
		latest = r.HistoryId
		for _, h := range r.History {
			for _, added := range h.MessagesAdded {
				if id := added.Message.Id; !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
		return nil
	})
	if isNotFound(err) {
		return nil, 0, fmt.Errorf("%w: %d", service.ErrHistoryExpired, historyID)
	}
	if err != nil {
		return nil, 0, err
	}
	return ids, latest, nil
}

// Get reads one mail: its sender address and its HTML part.
func (c *Client) Get(ctx context.Context, id string) (service.Mail, error) {
	m, err := c.api.Users.Messages.Get(me, id).Format("full").Context(ctx).Do()
	if isNotFound(err) {
		return service.Mail{}, fmt.Errorf("%w: %s", service.ErrMailGone, id)
	}
	if err != nil {
		return service.Mail{}, err
	}
	mail := service.Mail{ID: m.Id}
	if m.Payload == nil {
		return mail, nil
	}
	for _, h := range m.Payload.Headers {
		if strings.EqualFold(h.Name, "From") {
			mail.From = senderAddress(h.Value)
		}
	}
	mail.HTML, err = htmlPart(m.Payload)
	if err != nil {
		return service.Mail{}, fmt.Errorf("mail %s: %w", id, err)
	}
	return mail, nil
}

// Watch asks Gmail to publish inbox changes to the Pub/Sub topic
// ("projects/<id>/topics/<name>"). The watch lasts 7 days at most, so it is
// renewed daily; calling it again only extends it.
func (c *Client) Watch(ctx context.Context, topic string) (uint64, time.Time, error) {
	r, err := c.api.Users.Watch(me, &gmailapi.WatchRequest{
		TopicName:           topic,
		LabelIds:            []string{"INBOX"},
		LabelFilterBehavior: "include",
	}).Context(ctx).Do()
	if err != nil {
		return 0, time.Time{}, err
	}
	return r.HistoryId, time.UnixMilli(r.Expiration), nil
}

// senderAddress turns `Name <a@b>` into "a@b", lower case.
func senderAddress(from string) string {
	if a, err := mail.ParseAddress(from); err == nil {
		from = a.Address
	}
	return strings.ToLower(strings.TrimSpace(from))
}

// htmlPart returns the first text/html part, decoded; "" when there is none.
func htmlPart(p *gmailapi.MessagePart) (string, error) {
	if p.MimeType == "text/html" && p.Body != nil && p.Body.Data != "" {
		// Gmail sends base64url, with or without padding.
		b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p.Body.Data, "="))
		return string(b), err
	}
	for _, part := range p.Parts {
		if html, err := htmlPart(part); err != nil || html != "" {
			return html, err
		}
	}
	return "", nil
}

func isNotFound(err error) bool {
	var gerr *googleapi.Error
	return errors.As(err, &gerr) && gerr.Code == http.StatusNotFound
}
