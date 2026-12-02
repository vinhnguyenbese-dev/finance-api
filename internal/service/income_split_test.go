package service

import "testing"

func TestSplitIncome(t *testing.T) {
	spending := []CategoryTotal{
		{Code: "shop", Group: GroupWant, Amount: 3_500_000},
		{Code: "food", Group: GroupNeed, Amount: 3_000_000},
		{Code: "move", Group: GroupNeed, Amount: 1_000_000},
		{Code: "invest", Group: GroupInvest, Amount: 1_000_000},
		{Code: "debt", Group: GroupDebt, Amount: 500_000},
		{Amount: 200_000}, // uncategorized
	}
	got := SplitIncome(10_000_000, spending)

	want := []IncomeShare{
		{Group: GroupNeed, Name: "Thiết yếu", Amount: 4_000_000, Percent: 40, Max: 50},
		{Group: GroupWant, Name: "Mong muốn", Amount: 3_500_000, Percent: 35, Max: 30, OffTarget: true},
		{Group: GroupInvest, Name: "Đầu tư", Amount: 1_000_000, Percent: 10},
		{Group: GroupDebt, Name: "Trả nợ", Amount: 500_000, Percent: 5},
		{Group: "", Name: "Chưa phân loại", Amount: 200_000, Percent: 2},
		{Group: GroupLeft, Name: "Còn lại", Amount: 800_000, Percent: 8},
	}
	if got.Income != 10_000_000 || len(got.Groups) != len(want) {
		t.Fatalf("got %+v, want income 10000000 and %d groups", got, len(want))
	}
	for i := range want {
		if got.Groups[i] != want[i] {
			t.Errorf("group %d = %+v\nwant %+v", i, got.Groups[i], want[i])
		}
	}
	// The "20" of 50/30/20: invest + debt + what is left.
	saving := IncomeShare{Group: GroupSaving, Name: "Tích luỹ", Amount: 2_300_000, Percent: 23, Min: 20}
	if got.Saving != saving {
		t.Errorf("saving = %+v\nwant %+v", got.Saving, saving)
	}
}

// Spending more than the income: what is left is negative, and so is saving.
func TestSplitIncomeOverspent(t *testing.T) {
	got := SplitIncome(1_000_000, []CategoryTotal{{Code: "food", Group: GroupNeed, Amount: 1_500_000}})
	if len(got.Groups) != 5 {
		t.Fatalf("groups = %+v, want need, want, invest, debt, left", got.Groups)
	}
	if need := got.Groups[0]; need.Percent != 150 || !need.OffTarget {
		t.Errorf("need = %+v, want 150%% and off target", need)
	}
	if left := got.Groups[4]; left.Amount != -500_000 || left.Percent != -50 {
		t.Errorf("left = %+v, want -500000 at -50%%", left)
	}
	if got.Saving.Percent != -50 || !got.Saving.OffTarget {
		t.Errorf("saving = %+v, want -50%% and off target", got.Saving)
	}
}

// Without income there is nothing to divide by: no groups at all.
func TestSplitIncomeNoIncome(t *testing.T) {
	got := SplitIncome(0, []CategoryTotal{{Code: "food", Group: GroupNeed, Amount: 50_000}})
	if got.Groups != nil || got.Income != 0 {
		t.Errorf("got %+v, want no groups", got)
	}
}
