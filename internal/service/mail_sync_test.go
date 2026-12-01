package service

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

const testSender = "receipts@bank.example"

// fakeMailbox is an in-memory Mailbox. It records which reads were made.
type fakeMailbox struct {
	address    string
	current    uint64
	searchIDs  []string
	addedIDs   []string
	addedLast  uint64
	addedErr   error
	mails      map[string]Mail
	getErr     map[string]error
	searchedQ  []string
	addedSince []uint64
}

func (f *fakeMailbox) Profile(context.Context) (string, uint64, error) {
	return f.address, f.current, nil
}

func (f *fakeMailbox) Search(_ context.Context, q string) ([]string, error) {
	f.searchedQ = append(f.searchedQ, q)
	return f.searchIDs, nil
}

func (f *fakeMailbox) AddedSince(_ context.Context, id uint64) ([]string, uint64, error) {
	f.addedSince = append(f.addedSince, id)
	return f.addedIDs, f.addedLast, f.addedErr
}

func (f *fakeMailbox) Get(_ context.Context, id string) (Mail, error) {
	if err := f.getErr[id]; err != nil {
		return Mail{}, err
	}
	return f.mails[id], nil
}

// fakeSyncStore holds at most one saved history id, like table gmail_sync.
type fakeSyncStore struct {
	row   *repository.GetGmailSyncRow
	saved []repository.UpsertGmailSyncParams
}

func (f *fakeSyncStore) GetGmailSync(context.Context) (repository.GetGmailSyncRow, error) {
	if f.row == nil {
		return repository.GetGmailSyncRow{}, sql.ErrNoRows
	}
	return *f.row, nil
}

func (f *fakeSyncStore) UpsertGmailSync(_ context.Context, p repository.UpsertGmailSyncParams) error {
	f.saved = append(f.saved, p)
	return nil
}

// fakeMailImporter records the mails it was given.
type fakeMailImporter struct {
	got [][]Mail
	err error
}

func (f *fakeMailImporter) ImportMail(_ context.Context, mails []Mail) (ImportResult, error) {
	f.got = append(f.got, mails)
	return ImportResult{Imported: len(mails), Errors: []RowError{}}, f.err
}

func ids(mails []Mail) []string {
	out := make([]string, 0, len(mails))
	for _, m := range mails {
		out = append(out, m.ID)
	}
	return out
}

func TestMailSync(t *testing.T) {
	receipt := func(id string) Mail { return Mail{ID: id, From: testSender, HTML: "<p>" + id + "</p>"} }
	saved := func(address string, id uint64) *repository.GetGmailSyncRow {
		return &repository.GetGmailSyncRow{EmailAddress: address, HistoryID: id}
	}

	tests := []struct {
		name         string
		box          fakeMailbox
		stored       *repository.GetGmailSyncRow
		importErr    error
		wantErr      bool
		wantSearched bool
		wantSince    []uint64
		wantImported []string // ids passed to ImportMail; nil = not called
		wantSaved    *repository.UpsertGmailSyncParams
	}{
		{
			name:         "first sync searches and saves the profile history id",
			box:          fakeMailbox{address: "me@example.com", current: 500, searchIDs: []string{"m1"}, mails: map[string]Mail{"m1": receipt("m1")}},
			wantSearched: true,
			wantImported: []string{"m1"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 500},
		},
		{
			name:         "next sync reads from the saved history id",
			box:          fakeMailbox{address: "me@example.com", current: 500, addedIDs: []string{"m2"}, addedLast: 150, mails: map[string]Mail{"m2": receipt("m2")}},
			stored:       saved("me@example.com", 100),
			wantSince:    []uint64{100},
			wantImported: []string{"m2"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 150},
		},
		{
			name:         "expired history id falls back to search",
			box:          fakeMailbox{address: "me@example.com", current: 500, addedErr: ErrHistoryExpired, searchIDs: []string{"m1"}, mails: map[string]Mail{"m1": receipt("m1")}},
			stored:       saved("me@example.com", 100),
			wantSearched: true,
			wantSince:    []uint64{100},
			wantImported: []string{"m1"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 500},
		},
		{
			name:         "another mailbox starts over",
			box:          fakeMailbox{address: "me@example.com", current: 500, searchIDs: []string{"m1"}, mails: map[string]Mail{"m1": receipt("m1")}},
			stored:       saved("old@example.com", 100),
			wantSearched: true,
			wantImported: []string{"m1"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 500},
		},
		{
			name: "deleted mail is skipped and the mark moves on",
			box: fakeMailbox{address: "me@example.com", addedIDs: []string{"gone", "m2"}, addedLast: 150,
				mails: map[string]Mail{"m2": receipt("m2")}, getErr: map[string]error{"gone": ErrMailGone}},
			stored:       saved("me@example.com", 100),
			wantSince:    []uint64{100},
			wantImported: []string{"m2"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 150},
		},
		{
			name: "mail from another sender is not imported",
			box: fakeMailbox{address: "me@example.com", addedIDs: []string{"news", "m2"}, addedLast: 150,
				mails: map[string]Mail{"news": {ID: "news", From: "shop@example.com"}, "m2": receipt("m2")}},
			stored:       saved("me@example.com", 100),
			wantSince:    []uint64{100},
			wantImported: []string{"m2"},
			wantSaved:    &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 150},
		},
		{
			name:      "nothing new: the mark still moves on",
			box:       fakeMailbox{address: "me@example.com", addedLast: 160},
			stored:    saved("me@example.com", 150),
			wantSince: []uint64{150},
			wantSaved: &repository.UpsertGmailSyncParams{EmailAddress: "me@example.com", HistoryID: 160},
		},
		{
			name: "a mail cannot be read: nothing is saved",
			box: fakeMailbox{address: "me@example.com", addedIDs: []string{"m2"}, addedLast: 150,
				getErr: map[string]error{"m2": errors.New("connection reset")}},
			stored:    saved("me@example.com", 100),
			wantErr:   true,
			wantSince: []uint64{100},
		},
		{
			name:         "the import fails: nothing is saved",
			box:          fakeMailbox{address: "me@example.com", addedIDs: []string{"m2"}, addedLast: 150, mails: map[string]Mail{"m2": receipt("m2")}},
			stored:       saved("me@example.com", 100),
			importErr:    errors.New("database is down"),
			wantErr:      true,
			wantSince:    []uint64{100},
			wantImported: []string{"m2"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			box := tt.box
			store := &fakeSyncStore{row: tt.stored}
			imp := &fakeMailImporter{err: tt.importErr}
			svc := NewMailSyncService(&box, store, imp, testSender, "from:"+testSender+" newer_than:3d")

			_, err := svc.Sync(context.Background())

			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if searched := len(box.searchedQ) > 0; searched != tt.wantSearched {
				t.Errorf("searched = %v, want %v", searched, tt.wantSearched)
			}
			if tt.wantSearched && box.searchedQ[0] != "from:"+testSender+" newer_than:3d" {
				t.Errorf("search query = %q", box.searchedQ[0])
			}
			if !slices.Equal(box.addedSince, tt.wantSince) {
				t.Errorf("AddedSince calls = %v, want %v", box.addedSince, tt.wantSince)
			}
			var imported []string
			if len(imp.got) > 0 {
				imported = ids(imp.got[0])
			}
			if !slices.Equal(imported, tt.wantImported) {
				t.Errorf("imported = %v, want %v", imported, tt.wantImported)
			}
			switch {
			case tt.wantSaved == nil && len(store.saved) != 0:
				t.Errorf("saved %+v, want nothing saved", store.saved)
			case tt.wantSaved != nil && (len(store.saved) != 1 || store.saved[0] != *tt.wantSaved):
				t.Errorf("saved %+v, want %+v", store.saved, *tt.wantSaved)
			}
		})
	}
}
