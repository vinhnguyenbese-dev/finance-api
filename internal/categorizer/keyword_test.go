package categorizer

import (
	"context"
	"strings"
	"testing"
)

func TestKeywordCategorizer(t *testing.T) {
	k := NewKeywordCategorizer(DefaultKeywords)

	tests := []struct {
		name string
		in   Input
		want string // "" = no match
	}{
		{name: "grab ride", in: Input{Description: "GRAB*TRIP 12345"}, want: CodeMove},
		{name: "grab food beats grab", in: Input{Description: "GRAB FOOD don hang"}, want: CodeFood},
		{name: "lower case", in: Input{Description: "thanh toan circle k quan 1"}, want: CodeFood},
		{name: "vietnamese with accents", in: Input{Description: "Cơm trưa văn phòng"}, want: CodeFood},
		{name: "đ is matched as D", in: Input{Description: "Thanh toán tiền điện tháng 10"}, want: CodeBill},
		{name: "match in counterparty only", in: Input{Description: "thanh toan QR", Counterparty: "Highlands Coffee"}, want: CodeFood},
		{name: "salary", in: Input{Description: "CTY TNHH DEMO chi luong thang 10"}, want: CodeSalary},
		{name: "whole words only: BE is not BENH VIEN", in: Input{Description: "Bệnh viện Đa khoa"}, want: CodeHealth},
		{name: "whole words only: COM is not COMPANY", in: Input{Description: "COMPANY ABC"}, want: ""},
		{name: "no match", in: Input{Description: "Chuyen tien toi NGUYEN VAN A"}, want: ""},
		{name: "empty input", in: Input{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := k.Categorize(context.Background(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Code != tt.want {
				t.Fatalf("Code = %q, want %q", got.Code, tt.want)
			}
			if got.Found() && got.By != ByKeyword {
				t.Errorf("got %+v, want By=keyword", got)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	tests := map[string]string{
		"Grab*Trip":       " GRAB TRIP ",
		"  Tiền   điện  ": " TIEN DIEN ",
		"":                " ",
	}
	for in, want := range tests {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDefaultTags(t *testing.T) {
	k := NewKeywordCategorizer(DefaultTags)

	tests := []struct {
		name string
		in   Input
		want string // "" = no match
	}{
		{name: "tag at the start of the note", in: Input{Description: "fd com trua"}, want: CodeFood},
		{name: "upper case", in: Input{Description: "MV do xang"}, want: CodeMove},
		{name: "inside bank text with dots", in: Input{Description: "MBVCB.1234567.fd com trua.CT tu 0123 NGUYEN VAN A"}, want: CodeFood},
		{name: "whole words only: FDX is not FD", in: Input{Description: "FDX 123"}, want: ""},
		{name: "OT (overtime) is not a tag", in: Input{Description: "tien OT thang 11"}, want: ""},
		{name: "no tag", in: Input{Description: "Chuyen tien toi NGUYEN VAN A"}, want: ""},
		{name: "internal transfer", in: Input{Description: "nb nap vi"}, want: CodeInternal},
		{name: "eating out", in: Input{Description: "fdo lau cuoi tuan"}, want: CodeEatOut},
		{name: "fdo is not fd", in: Input{Description: "FDO tra sua"}, want: CodeEatOut},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := k.Categorize(context.Background(), tt.in)
			if err != nil {
				t.Fatal(err)
			}
			if got.Code != tt.want {
				t.Fatalf("Code = %q, want %q", got.Code, tt.want)
			}
		})
	}

	// Every tag is stored normalized and finds its own category, so a typo in
	// the list (lower case, a space) fails here instead of never matching.
	for _, tag := range DefaultTags {
		if Normalize(tag.Word) != " "+tag.Word+" " {
			t.Errorf("tag %q is not normalized", tag.Word)
		}
		got, _ := k.Categorize(context.Background(), Input{Description: "chuyen " + strings.ToLower(tag.Word) + " 50k"})
		if got.Code != tag.Code {
			t.Errorf("tag %q: Code = %q, want %q", tag.Word, got.Code, tag.Code)
		}
	}
}
