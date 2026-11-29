package categorizer

import (
	"context"
	"log/slog"
)

// Chain runs categorizers in order and stops at the first one that finds a
// category. It is itself a Categorizer, so callers do not know it is a chain.
//
// Order used in main: rules -> keywords -> AI. Learned rules come before
// keywords on purpose: if the user moved "GRAB FOOD" from Di chuyển to
// Ăn uống, the keyword GRAB would otherwise always win and the rule would
// never be used.
type Chain []Categorizer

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
