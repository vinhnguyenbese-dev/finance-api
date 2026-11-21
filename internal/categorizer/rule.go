package categorizer

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// RuleStore looks up a learned rule. *repository.Queries satisfies it.
// It returns sql.ErrNoRows when nothing was learned for counterparty.
type RuleStore interface {
	GetRuleCategoryCode(ctx context.Context, counterparty string) (string, error)
}

// RuleCategorizer applies the rules learned from the user's corrections
// (table category_rules): counterparty X -> category Y.
type RuleCategorizer struct {
	store RuleStore
}

// NewRuleCategorizer returns a RuleCategorizer reading rules from store.
func NewRuleCategorizer(store RuleStore) *RuleCategorizer {
	return &RuleCategorizer{store: store}
}

// Categorize matches the normalized counterparty exactly.
// No counterparty or no rule gives an empty Result.
func (r *RuleCategorizer) Categorize(ctx context.Context, in Input) (Result, error) {
	key := NormalizeCounterparty(in.Counterparty)
	if key == "" {
		return Result{}, nil
	}
	code, err := r.store.GetRuleCategoryCode(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return Result{}, nil
	}
	if err != nil {
		return Result{}, fmt.Errorf("look up rule for %q: %w", key, err)
	}
	return Result{Code: code, Confidence: 100, By: ByRule}, nil
}
