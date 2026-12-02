package categorizer

import (
	"context"
	"strings"
)

// Keyword maps a word or phrase found in a transaction to a category code.
type Keyword struct {
	Word string // already normalized: upper case, no accents
	Code string
}

// DefaultTags are short tags the user writes in a transfer note ("fd com
// trua") to pick the category directly. They run first in the chain, before
// learned rules: a tag is chosen per transaction, so it must beat a rule
// learned for the whole counterparty (one person, "fd" one day, "mv" the
// next). None is a Vietnamese syllable once accents are removed; "OTH", not
// "OT", because "tien OT" (overtime) is common. Salary has no tag: the
// employer writes that note, and the keyword LUONG covers it.
var DefaultTags = []Keyword{
	{"FD", CodeFood},
	{"FDO", CodeEatOut}, // "food out"
	{"MV", CodeMove},
	{"BL", CodeBill},
	{"SPP", CodeShop},
	{"HL", CodeHealth},
	{"ET", CodeEntertainment},
	{"TF", CodeTransfer},
	{"OTH", CodeOther},
	{"DPT", CodeDebt},
	{"INVT", CodeInvest},
	{"NB", CodeInternal}, // "noi bo": to or from another account of the user
}

// DefaultKeywords is ordered by priority: the first match wins. A slice, not
// a map, because Go iterates maps in random order, so with "GRAB FOOD" the
// result would change between runs. Longer, more specific phrases go first.
var DefaultKeywords = []Keyword{
	{"GRAB FOOD", CodeFood},
	{"GRABFOOD", CodeFood},
	{"SHOPEEFOOD", CodeFood},
	{"SHOPEE FOOD", CodeFood},
	{"BAEMIN", CodeFood},
	{"CIRCLE K", CodeFood},
	{"HIGHLANDS", CodeFood},
	{"PHUC LONG", CodeFood},
	{"STARBUCKS", CodeFood},
	{"KFC", CodeFood},
	{"COM", CodeFood},
	{"PHO", CodeFood},
	{"CAFE", CodeFood},

	{"GRAB", CodeMove},
	{"XANH SM", CodeMove},
	{"GOJEK", CodeMove},
	{"BE", CodeMove},
	{"PETROLIMEX", CodeMove},
	{"XANG", CodeMove},
	{"GUI XE", CodeMove},

	{"EVN", CodeBill},
	{"TIEN DIEN", CodeBill},
	{"TIEN NUOC", CodeBill},
	{"VIETTEL", CodeBill},
	{"VNPT", CodeBill},
	{"FPT TELECOM", CodeBill},
	{"INTERNET", CodeBill},

	{"SHOPEE", CodeShop},
	{"LAZADA", CodeShop},
	{"TIKI", CodeShop},

	{"NHA THUOC", CodeHealth},
	{"PHARMACITY", CodeHealth},
	{"LONG CHAU", CodeHealth},
	{"BENH VIEN", CodeHealth},

	{"CGV", CodeEntertainment},
	{"LOTTE CINEMA", CodeEntertainment},
	{"NETFLIX", CodeEntertainment},
	{"SPOTIFY", CodeEntertainment},

	{"LUONG", CodeSalary},
	{"SALARY", CodeSalary},
}

// KeywordCategorizer finds the first keyword that appears as whole words in
// the description or counterparty.
type KeywordCategorizer struct {
	keywords []Keyword
}

// NewKeywordCategorizer returns a KeywordCategorizer using keywords in order.
func NewKeywordCategorizer(keywords []Keyword) *KeywordCategorizer {
	return &KeywordCategorizer{keywords: keywords}
}

// Categorize never fails: no match simply gives an empty Result.
func (k *KeywordCategorizer) Categorize(_ context.Context, in Input) (Result, error) {
	text := Normalize(in.Counterparty + " " + in.Description)
	for _, kw := range k.keywords {
		// Padding with spaces matches whole words only: "BE" must not match "BENH VIEN".
		if strings.Contains(text, " "+kw.Word+" ") {
			return Result{Code: kw.Code, By: ByKeyword}, nil
		}
	}
	return Result{}, nil
}
