package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// Mail is one message read from the mailbox.
type Mail struct {
	ID   string // Gmail message id, unique within the mailbox
	From string // sender address only, e.g. "receipts@bank.example"
	HTML string // the text/html part, decoded
}

var (
	// ErrHistoryExpired means the saved history id is too old for Gmail to
	// list changes from (Gmail keeps about a week); sync starts over.
	ErrHistoryExpired = errors.New("gmail history id is too old")
	// ErrMailGone means the mail was deleted before it could be read; it
	// will never come back, so it must not hold the sync up.
	ErrMailGone = errors.New("mail was deleted before it was read")
)

// Mailbox is one Gmail inbox. internal/gmail implements it.
type Mailbox interface {
	// Profile returns the mailbox address and its current history id.
	Profile(ctx context.Context) (address string, historyID uint64, err error)
	// Search returns the ids of the mails matching a Gmail query, every page.
	Search(ctx context.Context, query string) ([]string, error)
	// AddedSince returns the ids of mails added after historyID and the
	// history id to resume from next time; ErrHistoryExpired when historyID
	// is too old.
	AddedSince(ctx context.Context, historyID uint64) (ids []string, latest uint64, err error)
	// Get reads one mail; ErrMailGone when it no longer exists.
	Get(ctx context.Context, id string) (Mail, error)
}

// SyncStore keeps the history id a sync reached. *repository.Queries
// satisfies it.
type SyncStore interface {
	GetGmailSync(ctx context.Context) (repository.GetGmailSyncRow, error)
	UpsertGmailSync(ctx context.Context, arg repository.UpsertGmailSyncParams) error
}

// MailImporter stores receipts read from mail. *ImportService satisfies it.
type MailImporter interface {
	ImportMail(ctx context.Context, mails []Mail) (ImportResult, error)
}

// MailSyncService brings new receipts from the mailbox into transactions,
// resuming from the history id it saved last time.
type MailSyncService struct {
	mu         sync.Mutex // one sync at a time: the schedule and push both call Sync
	box        Mailbox
	store      SyncStore
	importer   MailImporter
	sender     string // only mails from this address are read as receipts
	firstQuery string // Gmail query for the first sync and after the history id expires
}

// NewMailSyncService returns a MailSyncService that reads mails from sender.
func NewMailSyncService(box Mailbox, store SyncStore, imp MailImporter, sender, firstQuery string) *MailSyncService {
	return &MailSyncService{box: box, store: store, importer: imp, sender: sender, firstQuery: firstQuery}
}

// Sync imports the receipts that arrived since the last sync and saves the
// new history id. The id is saved only when every mail was dealt with: a
// network or database error returns before that, so the next sync reads the
// same mails again (stored ones are skipped as duplicates). Mails that can
// never be read (deleted, not a receipt) do not hold it up.
func (s *MailSyncService) Sync(ctx context.Context) (ImportResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Taken before reading mails: one that arrives meanwhile is read twice
	// at worst, never missed.
	address, current, err := s.box.Profile(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf("gmail profile: %w", err)
	}
	ids, next, err := s.newMailIDs(ctx, address, current)
	if err != nil {
		return ImportResult{}, err
	}

	var mails []Mail
	for _, id := range ids {
		m, err := s.box.Get(ctx, id)
		switch {
		case errors.Is(err, ErrMailGone):
			continue
		case err != nil:
			return ImportResult{}, fmt.Errorf("read mail %s: %w", id, err)
		}
		if strings.EqualFold(m.From, s.sender) {
			mails = append(mails, m)
		}
	}

	res := ImportResult{Errors: []RowError{}}
	if len(mails) > 0 {
		if res, err = s.importer.ImportMail(ctx, mails); err != nil {
			return res, err
		}
	}
	if err := s.store.UpsertGmailSync(ctx, repository.UpsertGmailSyncParams{EmailAddress: address, HistoryID: next}); err != nil {
		return res, fmt.Errorf("save gmail history id: %w", err)
	}
	return res, nil
}

// newMailIDs returns the ids of the mails to read and the history id to save
// once they are stored: changes since the saved id, or a search when there is
// no usable saved id (first sync, another mailbox, id too old).
func (s *MailSyncService) newMailIDs(ctx context.Context, address string, current uint64) ([]string, uint64, error) {
	saved, err := s.store.GetGmailSync(ctx)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return nil, 0, fmt.Errorf("read gmail history id: %w", err)
	case saved.EmailAddress == address:
		ids, latest, err := s.box.AddedSince(ctx, saved.HistoryID)
		if err == nil {
			return ids, latest, nil
		}
		if !errors.Is(err, ErrHistoryExpired) {
			return nil, 0, fmt.Errorf("gmail history: %w", err)
		}
	}
	ids, err := s.box.Search(ctx, s.firstQuery)
	if err != nil {
		return nil, 0, fmt.Errorf("gmail search: %w", err)
	}
	return ids, current, nil
}
