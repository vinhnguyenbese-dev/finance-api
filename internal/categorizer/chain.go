package categorizer

import (
	"context"
	"log/slog"
)

// Chain runs categorizers in order and stops at the first one that finds a
// category. It is itself a Categorizer, so callers do not know it is a chain.
//
// Order used in main: tags -> rules -> keywords -> AI (see NewDefaultChain).
type Chain []Categorizer

// NewDefaultChain returns the steps that need no AI, in the order main uses:
//
//  1. Tags the user writes in the transfer note ("fd com trua"): chosen per
//     transaction, so they beat a rule learned for the whole counterparty.
//  2. Rules learned from corrections, before keywords on purpose: if the
//     user moved "GRAB FOOD" from Di chuyển to Ăn uống, the keyword GRAB
//     would otherwise always win and the rule would never be used.
//  3. Default keywords.
//
// main appends the AI step when it is configured.
func NewDefaultChain(rules RuleStore) Chain {
	return Chain{
		NewKeywordCategorizer(DefaultTags),
		NewRuleCategorizer(rules),
		NewKeywordCategorizer(DefaultKeywords),
	}
}

// Categorize never returns an error: a failing step is logged and skipped
// (fallback to the next one). When nothing is found it returns the last
// step's answer, so an AI confidence that was too low is still reported.
func (c Chain) Categorize(ctx context.Context, in Input) (Result, error) {
	var last Result
	for _, step := range c {
		res, err := step.Categorize(ctx, in)
		if err != nil {
			slog.WarnContext(ctx, "categorizer step failed, trying next", "err", err)
			continue
		}
		if res.Found() {
			return res, nil
		}
		if res.By != "" {
			last = res
		}
	}
	return last, nil
}
