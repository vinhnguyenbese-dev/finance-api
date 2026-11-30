// Package categorizer guesses the category of a transaction from its text.
//
// Implementations run from cheap to expensive (learned rules, keywords, AI)
// and are combined with Chain. A result names a category by its fixed code
// (food, move, ...), so this package needs no database ids.
package categorizer

import (
	"context"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Category codes. They must match categories.code in db/seed/seed.sql.
const (
	CodeFood          = "food"
	CodeMove          = "move"
	CodeBill          = "bill"
	CodeShop          = "shop"
	CodeHealth        = "health"
	CodeEntertainment = "entertainment"
	CodeSalary        = "salary"
	CodeTransfer      = "transfer"
	CodeOther         = "other"
	CodeDebt          = "debt"   // borrowing, lending, and paying back
	CodeInvest        = "invest" // money put into savings, stocks, gold, ...

	// CodeInternal is money moved between the user's own accounts (bank to
	// e-wallet and back). It is neither income nor expense, so the reports
	// leave it out (db/query/stats.sql). Only a tag, a learned rule, or the
	// user sets it, never a keyword or the AI: a wrong guess would hide real
	// spending.
	CodeInternal = "internal"
)

// Who produced a Result.
const (
	ByRule    = "rule"
	ByKeyword = "keyword"
	ByAI      = "ai"
)

// Input is the part of a transaction a categorizer may look at.
// It never contains account numbers or balances.
type Input struct {
	Description  string
	Counterparty string
}

// Result is a categorizer's answer. Code == "" means "no category".
type Result struct {
	Code       string
	Confidence int    // 0-100
	By         string // ByRule, ByKeyword or ByAI
}

// Found reports whether the result names a category.
func (r Result) Found() bool { return r.Code != "" }

// Categorizer guesses a category. It returns a Result without Code when it
// has no answer, and an error only when it could not do its job (DB down,
// AI timeout, ...); callers then fall back to the next categorizer.
type Categorizer interface {
	Categorize(ctx context.Context, in Input) (Result, error)
}

// Normalize prepares text for matching: Vietnamese accents removed
// ("Cơm" -> "COM", "đ" -> "D"), upper case, every run of non letters or
// digits collapsed to one space, with a space at both ends so keywords can
// be matched as whole words: " GRAB TRIP ".
func Normalize(s string) string {
	var b strings.Builder
	b.WriteByte(' ')
	space := true
	for _, r := range norm.NFD.String(s) {
		switch {
		case unicode.Is(unicode.Mn, r): // combining accent mark
			continue
		case r == 'đ' || r == 'Đ':
			r = 'D'
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	if !space {
		b.WriteByte(' ')
	}
	return b.String()
}

// NormalizeCounterparty is the key used to store and look up learned rules:
// Normalize without the padding spaces, e.g. "Grab*Trip" -> "GRAB TRIP".
func NormalizeCounterparty(s string) string {
	return strings.TrimSpace(Normalize(s))
}
