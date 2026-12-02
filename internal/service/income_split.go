package service

import (
	"context"
	"time"
)

// Budget groups of the 50/30/20 rule, as stored in categories.budget_group:
// at most 50% of income on needs, at most 30% on wants, at least 20% saved.
// What is saved is the invest category: the emergency fund, index funds,
// gold. Debt repayments and what is left over are shown, with no target.
const (
	GroupNeed   = "need"
	GroupWant   = "want"
	GroupInvest = "invest" // saving and investing: the "20"
	GroupDebt   = "debt"

	GroupLeft = "left" // income not spent
)

// Targets of the 50/30/20 rule, in percent of income.
const (
	maxNeedPercent   = 50
	maxWantPercent   = 30
	minSavingPercent = 20
)

// IncomeShare is how much of a month's income went to one budget group.
type IncomeShare struct {
	Group     string // GroupNeed, ..., GroupLeft; "" = no group (uncategorized)
	Name      string
	Amount    int64   // VND; only GroupLeft can be negative (spent more than earned)
	Percent   float64 // share of income, for display only (1 decimal)
	Max       float64 // 50/30/20 target: at most this percent; 0 = none
	Min       float64 // 50/30/20 target: at least this percent; 0 = none
	OffTarget bool    // Percent is above Max or below Min
}

// IncomeSplit is a month's spending by budget group as shares of its income.
type IncomeSplit struct {
	Income int64
	Groups []IncomeShare // need, want, invest, debt, uncategorized (only when > 0), left; nil without income
}

// IncomeSplit returns the spending of the month that contains month per
// budget group, as shares of that month's income. Both totals leave out
// internal transfers, like every other report.
func (s *StatsService) IncomeSplit(ctx context.Context, month time.Time) (IncomeSplit, error) {
	totals, err := s.Monthly(ctx, month, month)
	if err != nil {
		return IncomeSplit{}, err
	}
	var income int64
	if len(totals) > 0 {
		income = totals[0].Income
	}
	spending, err := s.ByCategory(ctx, month)
	if err != nil {
		return IncomeSplit{}, err
	}
	return SplitIncome(income, spending), nil
}

// SplitIncome sums spending (ByCategory's rows, internal transfers already
// left out) per budget group and divides by income. Without income there is
// nothing to divide by, so Groups stays nil.
func SplitIncome(income int64, spending []CategoryTotal) IncomeSplit {
	split := IncomeSplit{Income: income}
	if income <= 0 {
		return split
	}

	sums := map[string]int64{}
	var spent int64
	for _, c := range spending {
		switch c.Group {
		case GroupNeed, GroupWant, GroupInvest, GroupDebt:
			sums[c.Group] += c.Amount
		default:
			sums[""] += c.Amount // uncategorized, or a category without a group
		}
		spent += c.Amount
	}
	left := income - spent

	share := func(group, name string, amount int64) IncomeShare {
		s := IncomeShare{Group: group, Name: name, Amount: amount}
		if amount < 0 {
			s.Percent = -Percent(-amount, income) // Percent rounds non-negative parts
		} else {
			s.Percent = Percent(amount, income)
		}
		return s
	}
	need := share(GroupNeed, "Thiết yếu", sums[GroupNeed])
	need.Max, need.OffTarget = maxNeedPercent, need.Percent > maxNeedPercent
	want := share(GroupWant, "Mong muốn", sums[GroupWant])
	want.Max, want.OffTarget = maxWantPercent, want.Percent > maxWantPercent
	save := share(GroupInvest, "Tiết kiệm, đầu tư", sums[GroupInvest])
	save.Min, save.OffTarget = minSavingPercent, save.Percent < minSavingPercent

	split.Groups = []IncomeShare{need, want, save, share(GroupDebt, "Trả nợ", sums[GroupDebt])}
	if sums[""] > 0 {
		split.Groups = append(split.Groups, share("", "Chưa phân loại", sums[""]))
	}
	// Income minus every expense: the same figure as the overview's
	// "Chênh lệch" tile, so the lines add up to the income.
	split.Groups = append(split.Groups, share(GroupLeft, "Chênh lệch", left))
	return split
}
