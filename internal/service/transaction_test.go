package service

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/vinhnguyenbese-dev/finance-api/internal/categorizer"
	"github.com/vinhnguyenbese-dev/finance-api/internal/repository"
)

// fakeRepo is an in-memory TransactionRepo. Set failWith to make every call fail.
type fakeRepo struct {
	rows       map[int64]repository.Transaction
	categories map[string]int64 // code -> id
	rules      map[string]int64 // counterparty -> category id
	nextID     int64
	failWith   error
	failRule   error // only UpsertCategoryRule fails

	splits      []repository.TransactionSplit // in insertion order
	nextSplitID int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		rows:       map[int64]repository.Transaction{},
		categories: map[string]int64{"food": 1, "move": 2, "other": 9},
		rules:      map[string]int64{},
	}
}

type fakeResult struct{ id int64 }

func (r fakeResult) LastInsertId() (int64, error) { return r.id, nil }
func (r fakeResult) RowsAffected() (int64, error) { return 1, nil }

func (f *fakeRepo) CreateTransaction(_ context.Context, p repository.CreateTransactionParams) (sql.Result, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	// The two unique keys of transactions: (source, external_ref) and bank_ref.
	// Like MySQL, NULLs never collide.
	for _, r := range f.rows {
		if (p.ExternalRef.Valid && r.Source == p.Source && r.ExternalRef == p.ExternalRef) ||
			(p.BankRef.Valid && r.BankRef == p.BankRef) {
			return nil, &mysql.MySQLError{Number: 1062, Message: "Duplicate entry"}
		}
	}
	f.nextID++
	f.rows[f.nextID] = repository.Transaction{
		ID: f.nextID, OccurredAt: p.OccurredAt, Amount: p.Amount, Description: p.Description,
		Counterparty: p.Counterparty, CategoryID: p.CategoryID, Source: p.Source, ExternalRef: p.ExternalRef,
		Note: p.Note, BankRef: p.BankRef,
	}
	return fakeResult{id: f.nextID}, nil
}

func (f *fakeRepo) GetTransaction(_ context.Context, id int64) (repository.Transaction, error) {
	if f.failWith != nil {
		return repository.Transaction{}, f.failWith
	}
	r, ok := f.rows[id]
	if !ok {
		return repository.Transaction{}, sql.ErrNoRows
	}
	return r, nil
}

func (f *fakeRepo) ListTransactionsByDateRange(_ context.Context, p repository.ListTransactionsByDateRangeParams) ([]repository.Transaction, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	var out []repository.Transaction
	for id := int64(1); id <= f.nextID; id++ {
		r, ok := f.rows[id]
		if ok && !r.OccurredAt.Before(p.FromDate) && r.OccurredAt.Before(p.ToDate) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeRepo) GetCategoryByCode(_ context.Context, code string) (repository.Category, error) {
	if f.failWith != nil {
		return repository.Category{}, f.failWith
	}
	id, ok := f.categories[code]
	if !ok {
		return repository.Category{}, sql.ErrNoRows
	}
	return repository.Category{ID: id, Code: code}, nil
}

func (f *fakeRepo) UpdateTransactionCategory(_ context.Context, p repository.UpdateTransactionCategoryParams) error {
	if f.failWith != nil {
		return f.failWith
	}
	r := f.rows[p.ID]
	r.CategoryID = p.CategoryID
	r.Note = p.Note
	r.UserCorrected = true
	f.rows[p.ID] = r
	return nil
}

func (f *fakeRepo) DeleteTransaction(_ context.Context, id int64) (int64, error) {
	if f.failWith != nil {
		return 0, f.failWith
	}
	if _, ok := f.rows[id]; !ok {
		return 0, nil
	}
	delete(f.rows, id)
	return 1, nil
}

func (f *fakeRepo) UpsertCategoryRule(_ context.Context, p repository.UpsertCategoryRuleParams) error {
	if f.failRule != nil {
		return f.failRule
	}
	f.rules[p.Counterparty] = p.CategoryID
	return nil
}

// clone copies the repo state, so fakeInTx can throw the copy away on error.
func (f *fakeRepo) clone() *fakeRepo {
	c := *f
	c.rows = map[int64]repository.Transaction{}
	for k, v := range f.rows {
		c.rows[k] = v
	}
	c.rules = map[string]int64{}
	for k, v := range f.rules {
		c.rules[k] = v
	}
	c.splits = append([]repository.TransactionSplit(nil), f.splits...)
	return &c
}

func (f *fakeRepo) CreateSplit(_ context.Context, p repository.CreateSplitParams) error {
	if f.failWith != nil {
		return f.failWith
	}
	f.nextSplitID++
	f.splits = append(f.splits, repository.TransactionSplit{
		ID: f.nextSplitID, TransactionID: p.TransactionID, CategoryID: p.CategoryID, Amount: p.Amount, Note: p.Note,
	})
	return nil
}

func (f *fakeRepo) DeleteSplits(_ context.Context, transactionID int64) error {
	if f.failWith != nil {
		return f.failWith
	}
	var keep []repository.TransactionSplit
	for _, s := range f.splits {
		if s.TransactionID != transactionID {
			keep = append(keep, s)
		}
	}
	f.splits = keep
	return nil
}

func (f *fakeRepo) ListSplitsByTransaction(_ context.Context, transactionID int64) ([]repository.TransactionSplit, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []repository.TransactionSplit{}
	for _, s := range f.splits {
		if s.TransactionID == transactionID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeRepo) ListSplitsByDateRange(_ context.Context, p repository.ListSplitsByDateRangeParams) ([]repository.TransactionSplit, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	out := []repository.TransactionSplit{}
	for _, s := range f.splits {
		at := f.rows[s.TransactionID].OccurredAt
		if !at.Before(p.FromDate) && at.Before(p.ToDate) {
			out = append(out, s)
		}
	}
	return out, nil
}

// fakeInTx mimics a DB transaction: fn works on a copy, which replaces the
// real state only when fn succeeds (commit) and is dropped otherwise (rollback).
func fakeInTx(repo *fakeRepo) TxFunc {
	return func(_ context.Context, fn func(TransactionRepo) error) error {
		work := repo.clone()
		if err := fn(work); err != nil {
			return err
		}
		*repo = *work
		return nil
	}
}

func newTestService(repo *fakeRepo, cat categorizer.Categorizer) *TransactionService {
	return NewTransactionService(repo, fakeInTx(repo), cat)
}

func (f *fakeRepo) ListCategories(context.Context) ([]repository.Category, error) {
	if f.failWith != nil {
		return nil, f.failWith
	}
	return []repository.Category{{ID: 1, Code: "food"}, {ID: 2, Code: "move"}}, nil
}

func date(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestTransactionServiceCreate(t *testing.T) {
	valid := CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -45000, Description: "  CIRCLE K  "}

	tests := []struct {
		name     string
		mutate   func(in *CreateTransactionInput)
		repoErr  error
		wantErr  error
		wantCat  *int64
		wantDesc string
	}{
		{name: "valid, no category", mutate: func(*CreateTransactionInput) {}, wantDesc: "CIRCLE K"},
		{name: "valid with category code", mutate: func(in *CreateTransactionInput) { in.CategoryCode = "food" }, wantCat: ptr(int64(1)), wantDesc: "CIRCLE K"},
		{name: "zero amount", mutate: func(in *CreateTransactionInput) { in.Amount = 0 }, wantErr: ErrInvalidAmount},
		{name: "missing date", mutate: func(in *CreateTransactionInput) { in.OccurredAt = time.Time{} }, wantErr: ErrInvalidDate},
		{name: "blank description", mutate: func(in *CreateTransactionInput) { in.Description = "   " }, wantErr: ErrInvalidDescription},
		// The columns are VARCHAR(255) characters: too long is a row error,
		// not a database error that would stop a sync for good.
		{name: "description of 255 characters", mutate: func(in *CreateTransactionInput) { in.Description = strings.Repeat("ă", 255) }, wantDesc: strings.Repeat("ă", 255)},
		{name: "description too long", mutate: func(in *CreateTransactionInput) { in.Description = strings.Repeat("ă", 256) }, wantErr: ErrInvalidInput},
		{name: "counterparty too long", mutate: func(in *CreateTransactionInput) { in.Counterparty = strings.Repeat("a", 256) }, wantErr: ErrInvalidInput},
		{name: "bad source", mutate: func(in *CreateTransactionInput) { in.Source = "pdf" }, wantErr: ErrInvalidSource},
		{name: "unknown category", mutate: func(in *CreateTransactionInput) { in.CategoryCode = "nope" }, wantErr: ErrUnknownCategory},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(newFakeRepo(), nil)
			in := valid
			tt.mutate(&in)

			got, err := svc.Create(context.Background(), in)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if got.ID == 0 || got.Description != tt.wantDesc || got.Source != "manual" {
				t.Errorf("got %+v", got)
			}
			if (got.CategoryID == nil) != (tt.wantCat == nil) || (got.CategoryID != nil && *got.CategoryID != *tt.wantCat) {
				t.Errorf("CategoryID = %v, want %v", got.CategoryID, tt.wantCat)
			}
		})
	}
}

func TestTransactionServiceCreateDuplicate(t *testing.T) {
	svc := newTestService(newFakeRepo(), nil)
	in := CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: 1, Description: "x", Source: "csv", ExternalRef: "R1"}

	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(context.Background(), in); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("second import err = %v, want ErrDuplicate", err)
	}
}

func TestTransactionServiceDBErrorIsWrapped(t *testing.T) {
	dbErr := errors.New("connection refused")
	repo := newFakeRepo()
	repo.failWith = dbErr
	svc := newTestService(repo, nil)

	_, err := svc.Create(context.Background(), CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: 1, Description: "x"})
	if !errors.Is(err, dbErr) {
		t.Fatalf("err = %v, want it to wrap %v", err, dbErr)
	}
}

func TestTransactionServiceGetNotFound(t *testing.T) {
	_, err := newTestService(newFakeRepo(), nil).Get(context.Background(), 42)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestTransactionServiceListByMonth(t *testing.T) {
	repo := newFakeRepo()
	svc := newTestService(repo, nil)
	ctx := context.Background()
	for _, d := range []string{"2026-10-31", "2026-11-01", "2026-11-30", "2026-12-01"} {
		if _, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date(d), Amount: -1, Description: d}); err != nil {
			t.Fatal(err)
		}
	}

	tests := []struct {
		month string
		want  int
	}{
		{"2026-11-15", 2}, // 1/11 và 30/11; 31/10 và 1/12 nằm ngoài
		{"2026-10-01", 1},
		{"2027-01-01", 0},
	}
	for _, tt := range tests {
		t.Run(tt.month, func(t *testing.T) {
			got, err := svc.ListByMonth(ctx, date(tt.month))
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || len(got) != tt.want {
				t.Fatalf("len = %d (nil=%v), want %d", len(got), got == nil, tt.want)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }

func TestTransactionServiceUpdateCategory(t *testing.T) {
	ctx := context.Background()
	svc := newTestService(newFakeRepo(), nil)
	tx, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "GRAB"})
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name    string
		id      int64
		code    string
		wantErr error
	}{
		{name: "ok", id: tx.ID, code: "move"},
		{name: "unknown transaction", id: 999, code: "move", wantErr: ErrNotFound},
		{name: "unknown category", id: tx.ID, code: "nope", wantErr: ErrUnknownCategory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := svc.UpdateCategory(ctx, tt.id, tt.code, "")
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("err = %v, want %v", err, tt.wantErr)
			}
			if tt.wantErr == nil && (got.CategoryID == nil || *got.CategoryID != 2 || !got.UserCorrected) {
				t.Errorf("got %+v, want category 2 and user_corrected", got)
			}
		})
	}
}

// fakeCategorizer always answers with res and err.
type fakeCategorizer struct {
	res categorizer.Result
	err error
}

func (f fakeCategorizer) Categorize(context.Context, categorizer.Input) (categorizer.Result, error) {
	return f.res, f.err
}

func TestTransactionServiceCreateUsesCategorizer(t *testing.T) {
	tests := []struct {
		name    string
		cat     fakeCategorizer
		in      CreateTransactionInput
		wantCat *int64
	}{
		{name: "guess when no category", cat: fakeCategorizer{res: categorizer.Result{Code: "move"}},
			in: CreateTransactionInput{Description: "GRAB*TRIP"}, wantCat: ptr(int64(2))},
		{name: "explicit category wins", cat: fakeCategorizer{res: categorizer.Result{Code: "move"}},
			in: CreateTransactionInput{Description: "GRAB*TRIP", CategoryCode: "food"}, wantCat: ptr(int64(1))},
		{name: "no guess", cat: fakeCategorizer{},
			in: CreateTransactionInput{Description: "???"}},
		{name: "categorizer error is not fatal", cat: fakeCategorizer{err: errors.New("db down")},
			in: CreateTransactionInput{Description: "???"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := newTestService(newFakeRepo(), tt.cat)
			tt.in.OccurredAt, tt.in.Amount = date("2026-11-20"), -1

			got, err := svc.Create(context.Background(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if (got.CategoryID == nil) != (tt.wantCat == nil) || (got.CategoryID != nil && *got.CategoryID != *tt.wantCat) {
				t.Errorf("CategoryID = %v, want %v", got.CategoryID, tt.wantCat)
			}
		})
	}
}

func TestUpdateCategoryLearnsRule(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	svc := newTestService(repo, nil)
	tx, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x", Counterparty: "Grab Food"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.UpdateCategory(ctx, tx.ID, "food", ""); err != nil {
		t.Fatal(err)
	}
	if got := repo.rules["GRAB FOOD"]; got != 1 {
		t.Fatalf("rule GRAB FOOD -> %d, want 1 (food); rules = %v", got, repo.rules)
	}
}

func TestUpdateCategoryRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	svc := newTestService(repo, nil)
	tx, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x", Counterparty: "GRAB"})
	if err != nil {
		t.Fatal(err)
	}

	ruleErr := errors.New("disk full")
	repo.failRule = ruleErr // the second write of the transaction fails
	if _, err := svc.UpdateCategory(ctx, tx.ID, "food", ""); !errors.Is(err, ruleErr) {
		t.Fatalf("err = %v, want %v", err, ruleErr)
	}

	got := repo.rows[tx.ID]
	if got.CategoryID.Valid || got.UserCorrected {
		t.Errorf("transaction changed although the update failed: %+v", got)
	}
	if len(repo.rules) != 0 {
		t.Errorf("rules = %v, want none", repo.rules)
	}
}

// A transaction is a duplicate when it repeats the document number of the
// same source, or the bank's order number from any source.
func TestCreateDuplicateBankRefAcrossSources(t *testing.T) {
	ctx := context.Background()
	in := func(source, ref, bankRef string) CreateTransactionInput {
		return CreateTransactionInput{OccurredAt: date("2026-11-30"), Amount: -5000, Description: "x",
			Source: source, ExternalRef: ref, BankRef: bankRef}
	}

	t.Run("email source is accepted", func(t *testing.T) {
		repo := newFakeRepo()
		tx, err := newTestService(repo, nil).Create(ctx, in("email", "gmail-msg-1", "12345678901"))
		if err != nil {
			t.Fatal(err)
		}
		if got := repo.rows[tx.ID]; got.Source != "email" || got.BankRef.String != "12345678901" {
			t.Errorf("stored %+v", got)
		}
	})
	t.Run("same order number from another source", func(t *testing.T) {
		svc := newTestService(newFakeRepo(), nil)
		if _, err := svc.Create(ctx, in("xlsx", "5416 - 61797", "12345678901")); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Create(ctx, in("email", "gmail-msg-1", "12345678901")); !errors.Is(err, ErrDuplicate) {
			t.Errorf("err = %v, want ErrDuplicate", err)
		}
	})
	t.Run("same document number without an order number", func(t *testing.T) {
		svc := newTestService(newFakeRepo(), nil)
		if _, err := svc.Create(ctx, in("xlsx", "CT1", "")); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Create(ctx, in("xlsx", "CT1", "")); !errors.Is(err, ErrDuplicate) {
			t.Errorf("err = %v, want ErrDuplicate", err)
		}
	})
	t.Run("rows without an order number never collide", func(t *testing.T) {
		repo := newFakeRepo()
		svc := newTestService(repo, nil)
		a, errA := svc.Create(ctx, in("xlsx", "CT1", ""))
		b, errB := svc.Create(ctx, in("xlsx", "CT2", ""))
		if errA != nil || errB != nil {
			t.Fatalf("errs = %v, %v", errA, errB)
		}
		if repo.rows[a.ID].BankRef.Valid || repo.rows[b.ID].BankRef.Valid {
			t.Errorf("bank_ref = %+v, %+v; want NULL", repo.rows[a.ID].BankRef, repo.rows[b.ID].BankRef)
		}
	})
}

func TestTransactionServiceNote(t *testing.T) {
	ctx := context.Background()
	long := strings.Repeat("ă", MaxNoteLength+1) // counted in characters, not bytes

	t.Run("update keeps the note with any category", func(t *testing.T) {
		svc := newTestService(newFakeRepo(), nil)
		tx, _ := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x"})
		for _, code := range []string{"food", "other"} {
			got, err := svc.UpdateCategory(ctx, tx.ID, code, "  ăn trưa với khách  ")
			if err != nil {
				t.Fatal(err)
			}
			if got.Note == nil || *got.Note != "ăn trưa với khách" {
				t.Errorf("%s: Note = %v, want ăn trưa với khách", code, got.Note)
			}
		}

		// An empty note clears it.
		got, err := svc.UpdateCategory(ctx, tx.ID, "food", " ")
		if err != nil {
			t.Fatal(err)
		}
		if got.Note != nil {
			t.Errorf("Note = %q, want none", *got.Note)
		}
	})

	t.Run("create keeps the note, categorized or not", func(t *testing.T) {
		svc := newTestService(newFakeRepo(), nil)
		food, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x", CategoryCode: "food", Note: "ăn trưa"})
		if err != nil {
			t.Fatal(err)
		}
		none, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "y", Note: "học phí"})
		if err != nil {
			t.Fatal(err)
		}
		if food.Note == nil || *food.Note != "ăn trưa" || none.Note == nil || *none.Note != "học phí" {
			t.Errorf("food.Note = %v, none.Note = %v; want ăn trưa and học phí", food.Note, none.Note)
		}
	})

	t.Run("too long", func(t *testing.T) {
		svc := newTestService(newFakeRepo(), nil)
		tx, _ := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x"})
		if _, err := svc.UpdateCategory(ctx, tx.ID, "food", long); !errors.Is(err, ErrInvalidNote) {
			t.Errorf("update err = %v, want ErrInvalidNote", err)
		}
		_, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-11-20"), Amount: -1, Description: "x", Note: long})
		if !errors.Is(err, ErrInvalidNote) {
			t.Errorf("create err = %v, want ErrInvalidNote", err)
		}
		if _, err := svc.UpdateCategory(ctx, tx.ID, "food", long[:len(long)-len("ă")]); err != nil {
			t.Errorf("%d characters: err = %v, want ok", MaxNoteLength, err)
		}
	})
}

func TestTransactionServiceDelete(t *testing.T) {
	ctx := context.Background()
	repo := newFakeRepo()
	svc := newTestService(repo, nil)
	tx, err := svc.Create(ctx, CreateTransactionInput{OccurredAt: date("2026-12-02"), Amount: -7000, Description: "nhập nhầm"})
	if err != nil {
		t.Fatal(err)
	}

	if err := svc.Delete(ctx, tx.ID); err != nil {
		t.Fatalf("Delete = %v, want nil", err)
	}
	if _, err := svc.Get(ctx, tx.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("Get after Delete err = %v, want ErrNotFound", err)
	}
	// Deleting it again, or an id that never existed, is not found.
	if err := svc.Delete(ctx, tx.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Delete err = %v, want ErrNotFound", err)
	}

	repo.failWith = errors.New("connection refused")
	if err := svc.Delete(ctx, 99); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("db down err = %v, want the database error", err)
	}
}
