package categorizer

import (
	"context"
	"log/slog"
)

// Chain runs categorizers in order and stops at the first one that finds a
// category. It is itself a Categorizer, so callers do not know it is a chain.
//
// Order used in main: tags -> rules -> keywords (see NewDefaultChain).
type Chain []Categorizer

// NewDefaultChain returns the steps in the order main uses:
//
//  1. Tags the user writes in the transfer note ("fd com trua"): chosen per
//     transaction, so they beat a rule learned for the whole counterparty.
//  2. Rules learned from corrections, before keywords on purpose: if the
//     user moved "GRAB FOOD" from Di chuyển to Ăn uống, the keyword GRAB
//     would otherwise always win and the rule would never be used.
//  3. Default keywords.
func NewDefaultChain(rules RuleStore) Chain {
	return Chain{
		NewKeywordCategorizer(DefaultTags),
		NewRuleCategorizer(rules),
		NewKeywordCategorizer(DefaultKeywords),
	}
}

// Categorize never returns an error: a failing step is logged and skipped
// (fallback to the next one). When no step finds a category it returns an
// empty Result.
func (c Chain) Categorize(ctx context.Context, in Input) (Result, error) {
	for _, step := range c {
		res, err := step.Categorize(ctx, in)
		if err != nil {
			slog.WarnContext(ctx, "categorizer step failed, trying next", "err", err)
			continue
		}
		if res.Found() {
			return res, nil
		}
	}
	return Result{}, nil
}
