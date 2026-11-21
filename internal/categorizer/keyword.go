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
			return Result{Code: kw.Code, Confidence: 100, By: ByKeyword}, nil
		}
	}
	return Result{}, nil
}
