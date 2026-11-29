package categorizer

import (
	"context"
	"database/sql"
	"errors"
	"testing"
)

// step is a fake categorizer that records that it was called.
type step struct {
	name  string
	res   Result
	err   error
	calls *[]string
}

func (s step) Categorize(context.Context, Input) (Result, error) {
	*s.calls = append(*s.calls, s.name)
	return s.res, s.err
}

func TestChain(t *testing.T) {
	found := func(code string) Result { return Result{Code: code, By: ByKeyword, Confidence: 100} }

	tests := []struct {
		name      string
		steps     func(calls *[]string) Chain
		wantCode  string
		wantCalls []string
	}{
		{
			name: "stops at first match",
			steps: func(c *[]string) Chain {
				return Chain{step{"rule", Result{}, nil, c}, step{"keyword", found("food"), nil, c}, step{"ai", found("other"), nil, c}}
			},
			wantCode: "food", wantCalls: []string{"rule", "keyword"},
		},
		{
			name: "first step wins",
			steps: func(c *[]string) Chain {
				return Chain{step{"rule", found("food"), nil, c}, step{"keyword", found("move"), nil, c}}
			},
			wantCode: "food", wantCalls: []string{"rule"},
		},
		{
			name: "error falls back to next step",
			steps: func(c *[]string) Chain {
				return Chain{step{"rule", Result{}, errors.New("db down"), c}, step{"keyword", found("move"), nil, c}}
			},
			wantCode: "move", wantCalls: []string{"rule", "keyword"},
		},
		{
			name: "nothing found",
			steps: func(c *[]string) Chain {
				return Chain{step{"rule", Result{}, nil, c}, step{"keyword", Result{}, nil, c}}
			},
			wantCode: "", wantCalls: []string{"rule", "keyword"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var calls []string
			got, err := tt.steps(&calls).Categorize(context.Background(), Input{})
			if err != nil {
				t.Fatal(err)
			}
			if got.Code != tt.wantCode {
				t.Errorf("Code = %q, want %q", got.Code, tt.wantCode)
			}
			if len(calls) != len(tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", calls, tt.wantCalls)
			}
			for i := range calls {
				if calls[i] != tt.wantCalls[i] {
					t.Fatalf("calls = %v, want %v", calls, tt.wantCalls)
				}
			}
		})
	}
}

func TestChainKeepsLowConfidenceAIAnswer(t *testing.T) {
	var calls []string
	low := Result{Confidence: 40, By: ByAI}
	got, _ := Chain{step{"keyword", Result{}, nil, &calls}, step{"ai", low, nil, &calls}}.Categorize(context.Background(), Input{})
	if got != low {
		t.Fatalf("got %+v, want %+v", got, low)
	}
}

// fakeRules is an in-memory RuleStore.
type fakeRules map[string]string

func (f fakeRules) GetRuleCategoryCode(_ context.Context, counterparty string) (string, error) {
	code, ok := f[counterparty]
	if !ok {
		return "", sql.ErrNoRows
	}
	return code, nil
}

func TestRuleCategorizer(t *testing.T) {
	r := NewRuleCategorizer(fakeRules{"GRAB FOOD": CodeFood})

	tests := []struct {
		in   Input
		want string
	}{
		{Input{Counterparty: "Grab Food"}, CodeFood}, // normalized before lookup
		{Input{Counterparty: "GRAB"}, ""},
		{Input{Description: "GRAB FOOD"}, ""}, // rules match the counterparty only
	}
	for _, tt := range tests {
		got, err := r.Categorize(context.Background(), tt.in)
		if err != nil {
			t.Fatal(err)
		}
		if got.Code != tt.want {
			t.Errorf("%+v: Code = %q, want %q", tt.in, got.Code, tt.want)
		}
	}
}
