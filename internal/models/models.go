package models

import (
	"strings"
	"time"
)

// TimeRange represents the chart history range.
type TimeRange string

const (
	Range1H  TimeRange = "1H"
	Range24H TimeRange = "24H"
	Range7D  TimeRange = "7D"
	Range30D TimeRange = "30D"
)

// Holding represents a single portfolio position.
type Holding struct {
	Symbol   string  `yaml:"symbol"`
	Shares   float64 `yaml:"shares"`
	AvgPrice float64 `yaml:"avg_price"`
	Currency string  `yaml:"currency"`
}

// Portfolio is the top-level portfolio YAML structure.
type Portfolio struct {
	Holdings []Holding `yaml:"holdings"`
}

// MergeHoldings collapses duplicate symbols (matched case-insensitively)
// into a single position per symbol using a weighted average cost:
// new_avg = (old_shares * old_avg + added_shares * added_avg) / total.
// The first-seen symbol spelling and currency win.
func MergeHoldings(holdings []Holding) []Holding {
	merged := make([]Holding, 0, len(holdings))
	index := make(map[string]int, len(holdings))
	for _, h := range holdings {
		key := strings.ToUpper(strings.TrimSpace(h.Symbol))
		if key == "" {
			continue
		}
		if i, ok := index[key]; ok {
			oldShares, oldAvg := merged[i].Shares, merged[i].AvgPrice
			merged[i].Shares = oldShares + h.Shares
			merged[i].AvgPrice = (oldShares*oldAvg + h.Shares*h.AvgPrice) / merged[i].Shares
			continue
		}
		index[key] = len(merged)
		merged = append(merged, h)
	}
	return merged
}

// NewsItem from Yahoo Finance search API.
type NewsItem struct {
	Headline string `json:"title"`
	URL      string `json:"link"`
	Source   string `json:"publisher"`
	Datetime int64  `json:"providerPublishTime"`
	Summary  string `json:"summary"`
	Related  string `json:"-"` // populated by the fetch code
}

// Quote represents a snapshot of an asset's price.
type Quote struct {
	Symbol      string
	Price       float64
	ChangePct   float64
	LastUpdated time.Time
}

// Candle represents a single data point in a historical chart.
type Candle struct {
	Timestamp time.Time
	Open      float64
	High      float64
	Low       float64
	Close     float64
	Volume    float64
}
