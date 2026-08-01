package models

import (
	"math"
	"testing"
)

func TestMergeHoldingsWeightedAverage(t *testing.T) {
	holdings := []Holding{
		{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"},
		{Symbol: "aapl", Shares: 30, AvgPrice: 200, Currency: "CAD"},
		{Symbol: "MSFT", Shares: 5, AvgPrice: 50, Currency: "USD"},
	}
	got := MergeHoldings(holdings)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}

	merged := got[0]
	if merged.Symbol != "AAPL" {
		t.Errorf("symbol = %q, want first-seen spelling AAPL", merged.Symbol)
	}
	if merged.Currency != "USD" {
		t.Errorf("currency = %q, want first-seen USD", merged.Currency)
	}
	if merged.Shares != 40 {
		t.Errorf("shares = %v, want 40", merged.Shares)
	}
	wantAvg := (10*100 + 30*200) / 40.0
	if math.Abs(merged.AvgPrice-wantAvg) > 1e-9 {
		t.Errorf("avg = %v, want %v", merged.AvgPrice, wantAvg)
	}
}

func TestMergeHoldingsChained(t *testing.T) {
	// Merging three buys in one pass must equal merging incrementally.
	holdings := []Holding{
		{Symbol: "AAPL", Shares: 10, AvgPrice: 100},
		{Symbol: "AAPL", Shares: 10, AvgPrice: 200},
		{Symbol: "AAPL", Shares: 20, AvgPrice: 50},
	}
	got := MergeHoldings(holdings)
	if len(got) != 1 {
		t.Fatalf("len = %d, want 1", len(got))
	}
	if got[0].Shares != 40 {
		t.Errorf("shares = %v, want 40", got[0].Shares)
	}
	wantAvg := (10*100 + 10*200 + 20*50) / 40.0
	if math.Abs(got[0].AvgPrice-wantAvg) > 1e-9 {
		t.Errorf("avg = %v, want %v", got[0].AvgPrice, wantAvg)
	}
}

func TestMergeHoldingsEmpty(t *testing.T) {
	if got := MergeHoldings(nil); got != nil && len(got) != 0 {
		t.Errorf("nil input produced %v, want empty", got)
	}
}
