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

	// 50/30/20: needs at most 50%, wants at most 30%, at least 20% saved,
	// and what is saved is the invest category (emergency fund, funds, gold)
	// plus debt repayments. Debt repayments get their own line; the 20%
	// target sits on the saving line but counts both.
	want := []IncomeShare{
		{Group: GroupNeed, Name: "Thiết yếu", Amount: 4_000_000, Percent: 40, Max: 50},
		{Group: GroupWant, Name: "Mong muốn", Amount: 3_500_000, Percent: 35, Max: 30, OffTarget: true},
		{Group: GroupInvest, Name: "Tiết kiệm, đầu tư", Amount: 1_000_000, Percent: 10, Min: 20, MinWithDebt: true, OffTarget: true},
		{Group: GroupDebt, Name: "Trả nợ", Amount: 500_000, Percent: 5},
		{Group: "", Name: "Chưa phân loại", Amount: 200_000, Percent: 2},
		{Group: GroupLeft, Name: "Chênh lệch", Amount: 800_000, Percent: 8},
	}
	if got.Income != 10_000_000 || len(got.Groups) != len(want) {
		t.Fatalf("got %+v, want income 10000000 and %d groups", got, len(want))
	}
	for i := range want {
		if got.Groups[i] != want[i] {
			t.Errorf("group %d = %+v\nwant %+v", i, got.Groups[i], want[i])
		}
	}
}

// Saving and debt repayments together at 20% or more meet the target.
func TestSplitIncomeSavingOnTarget(t *testing.T) {
	got := SplitIncome(10_000_000, []CategoryTotal{
		{Code: "invest", Group: GroupInvest, Amount: 1_500_000},
		{Code: "debt", Group: GroupDebt, Amount: 500_000},
	})
	if save := got.Groups[2]; save.Group != GroupInvest || save.Amount != 1_500_000 || save.Percent != 15 || save.OffTarget {
		t.Errorf("saving = %+v, want 15%% and on target with the 5%% of debt", save)
	}
	if debt := got.Groups[3]; debt.Group != GroupDebt || debt.Amount != 500_000 || debt.Min != 0 {
		t.Errorf("debt = %+v, want its own line of 500000 without a target", debt)
	}
}

// Spending more than the income: what is left is negative.
func TestSplitIncomeOverspent(t *testing.T) {
	got := SplitIncome(1_000_000, []CategoryTotal{{Code: "food", Group: GroupNeed, Amount: 1_500_000}})
	if len(got.Groups) != 5 {
		t.Fatalf("groups = %+v, want need, want, saving, debt, left", got.Groups)
	}
	if need := got.Groups[0]; need.Percent != 150 || !need.OffTarget {
		t.Errorf("need = %+v, want 150%% and off target", need)
	}
	if save := got.Groups[2]; save.Percent != 0 || !save.OffTarget {
		t.Errorf("saving = %+v, want 0%% and off target", save)
	}
	if left := got.Groups[4]; left.Amount != -500_000 || left.Percent != -50 {
		t.Errorf("left = %+v, want -500000 at -50%%", left)
	}
}

// Without income there is nothing to divide by: no groups at all.
func TestSplitIncomeNoIncome(t *testing.T) {
	got := SplitIncome(0, []CategoryTotal{{Code: "food", Group: GroupNeed, Amount: 50_000}})
	if got.Groups != nil || got.Income != 0 {
		t.Errorf("got %+v, want no groups", got)
	}
}
