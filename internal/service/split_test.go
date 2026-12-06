package service

import (
	"context"
	"errors"
	"testing"
)

// Category ids of the fake repo used by the split tests (see newSplitRepo).
const (
	testFoodID  = 1
	testMoveID  = 2
	testShopID  = 5
	testOtherID = 9
	testDebtID  = 11
)

func newSplitRepo() *fakeRepo {
	repo := newFakeRepo()
	repo.categories["debt"] = testDebtID
	repo.categories["shop"] = testShopID
	return repo
}

// addTx stores one transaction of amount in category code, sent to "ME".
func addTx(t *testing.T, s *TransactionService, amount int64, code string) Transaction {
	t.Helper()
	tx, err := s.Create(context.Background(), CreateTransactionInput{
		OccurredAt:   date("2026-11-20"),
		Amount:       amount,
		Description:  "CK cho me",
		Counterparty: "ME",
		CategoryCode: code,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return tx
}

// partsOf turns splits into comparable values: category id (0 = none) and amount.
func partsOf(splits []Split) [][2]int64 {
	var out [][2]int64
	for _, s := range splits {
		var id int64
		if s.CategoryID != nil {
			id = *s.CategoryID
		}
		out = append(out, [2]int64{id, s.Amount})
	}
	return out
}

func equalParts(a, b [][2]int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSplit_StoresPartsWithTheTransactionSign(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	tx := addTx(t, s, -3_000_000, "move")

	got, err := s.Split(context.Background(), tx.ID, []SplitInput{{CategoryCode: "debt", Amount: 1_000_000}})
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	want := [][2]int64{{testDebtID, -1_000_000}}
	if !equalParts(partsOf(got.Splits), want) {
		t.Errorf("Splits = %v, want %v", partsOf(got.Splits), want)
	}
	if len(repo.splits) != 1 || repo.splits[0].Amount != -1_000_000 || repo.splits[0].TransactionID != tx.ID {
		t.Errorf("stored splits = %+v, want one part of -1000000 on transaction %d", repo.splits, tx.ID)
	}
	if got.Amount != -3_000_000 {
		t.Errorf("Amount = %d, want the original -3000000", got.Amount)
	}
}

func TestSplit_IncomeKeepsPositiveSign(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	tx := addTx(t, s, 15_000_000, "move")

	got, err := s.Split(context.Background(), tx.ID, []SplitInput{{CategoryCode: "other", Amount: 2_000_000}})
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	want := [][2]int64{{testOtherID, 2_000_000}}
	if !equalParts(partsOf(got.Splits), want) {
		t.Errorf("Splits = %v, want %v", partsOf(got.Splits), want)
	}
}

func TestSplit_Rejects(t *testing.T) {
	six := make([]SplitInput, 6)
	for i := range six {
		six[i] = SplitInput{CategoryCode: "debt", Amount: 1}
	}
	tests := []struct {
		name    string
		missing bool // split a transaction id that does not exist
		parts   []SplitInput
		want    error
	}{
		{"zero part", false, []SplitInput{{"debt", 0}}, ErrInvalidSplit},
		{"negative part", false, []SplitInput{{"debt", -5}}, ErrInvalidSplit},
		{"parts equal the amount", false, []SplitInput{{"debt", 1_000_000}, {"shop", 2_000_000}}, ErrInvalidSplit},
		{"parts above the amount", false, []SplitInput{{"debt", 3_500_000}}, ErrInvalidSplit},
		{"six parts", false, six, ErrInvalidSplit},
		{"unknown category", false, []SplitInput{{"nope", 1000}}, ErrUnknownCategory},
		{"missing transaction", true, []SplitInput{{"debt", 1000}}, ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newSplitRepo()
			s := newTestService(repo, nil)
			tx := addTx(t, s, -3_000_000, "move")
			if _, err := s.Split(context.Background(), tx.ID, []SplitInput{{"shop", 500_000}}); err != nil {
				t.Fatalf("first split: %v", err)
			}

			id := tx.ID
			if tt.missing {
				id = 999
			}
			_, err := s.Split(context.Background(), id, tt.parts)
			if !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if len(repo.splits) != 1 || repo.splits[0].CategoryID.Int64 != testShopID {
				t.Errorf("stored splits = %+v, want the first split kept", repo.splits)
			}
		})
	}
}

func TestSplit_ReplacesOldParts(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	tx := addTx(t, s, -3_000_000, "move")
	ctx := context.Background()

	if _, err := s.Split(ctx, tx.ID, []SplitInput{{"debt", 1_000_000}}); err != nil {
		t.Fatalf("first split: %v", err)
	}
	got, err := s.Split(ctx, tx.ID, []SplitInput{{"shop", 500_000}})
	if err != nil {
		t.Fatalf("second split: %v", err)
	}
	want := [][2]int64{{testShopID, -500_000}}
	if !equalParts(partsOf(got.Splits), want) {
		t.Errorf("Splits = %v, want %v", partsOf(got.Splits), want)
	}
	if len(repo.splits) != 1 {
		t.Errorf("stored %d splits, want 1", len(repo.splits))
	}
}

func TestSplit_EmptyClears(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	tx := addTx(t, s, -3_000_000, "move")
	ctx := context.Background()

	if _, err := s.Split(ctx, tx.ID, []SplitInput{{"debt", 1_000_000}}); err != nil {
		t.Fatalf("split: %v", err)
	}
	got, err := s.Split(ctx, tx.ID, nil)
	if err != nil {
		t.Fatalf("clear: %v", err)
	}
	if got.Splits != nil || len(repo.splits) != 0 {
		t.Errorf("Splits = %v, stored = %v, want none", got.Splits, repo.splits)
	}
}

func TestSplit_LearnsNoRule(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	tx := addTx(t, s, -3_000_000, "move")

	got, err := s.Split(context.Background(), tx.ID, []SplitInput{{"debt", 1_000_000}})
	if err != nil {
		t.Fatalf("Split: %v", err)
	}
	if len(repo.rules) != 0 {
		t.Errorf("rules = %v, want none learned", repo.rules)
	}
	if got.CategoryID == nil || *got.CategoryID != testMoveID || got.UserCorrected {
		t.Errorf("category = %v corrected = %v, want move and not corrected", got.CategoryID, got.UserCorrected)
	}
}

func TestListByMonth_AttachesSplits(t *testing.T) {
	repo := newSplitRepo()
	s := newTestService(repo, nil)
	split := addTx(t, s, -3_000_000, "move")
	plain := addTx(t, s, -45_000, "food")
	ctx := context.Background()
	if _, err := s.Split(ctx, split.ID, []SplitInput{{"debt", 1_000_000}}); err != nil {
		t.Fatalf("split: %v", err)
	}

	list, err := s.ListByMonth(ctx, date("2026-11-01"))
	if err != nil {
		t.Fatalf("ListByMonth: %v", err)
	}
	for _, tx := range list {
		switch tx.ID {
		case split.ID:
			want := [][2]int64{{testDebtID, -1_000_000}}
			if !equalParts(partsOf(tx.Splits), want) {
				t.Errorf("split tx parts = %v, want %v", partsOf(tx.Splits), want)
			}
		case plain.ID:
			if tx.Splits != nil {
				t.Errorf("plain tx parts = %v, want nil", tx.Splits)
			}
		}
	}
}
