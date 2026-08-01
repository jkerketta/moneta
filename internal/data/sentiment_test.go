package data

import (
	"testing"

	"github.com/jkerketta/stocktui/internal/models"
)

func TestScoreHeadlineWordBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		headline string
		want     int // 0 = neutral, >0 = bullish words, <0 = bearish words
	}{
		{"substring traps stay neutral", "Executive dismissals after board reshuffle", 0},
		{"win not twin", "Twin brothers celebrate win in window market", 1},
		{"miss not dismiss", "Dismissed analyst says estimate was missed", -1},
		{"cut not executive", "Executive bonuses safe after cost review", 0},
		{"hyphenated phrases", "Record-high close for tech stocks", 1},
		{"space phrases", "Record high close for tech stocks", 1},
		{"hyphenated bearish", "Sell-off deepens on recession fears", -3},
		{"bullish headline", "NVIDIA beats earnings, revenue surges to record high", 3},
		{"bearish headline", "Layoffs loom as company cuts jobs and sales plunge", -3},
		{"suffixes do not leak", "Cutting costs after missing revenue forecasts", -2},
		{"empty headline", "", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := scoreHeadline(tt.headline)
			if got != tt.want {
				t.Errorf("scoreHeadline(%q) = %d, want %d", tt.headline, got, tt.want)
			}
		})
	}
}

func TestScoreSentimentLabels(t *testing.T) {
	news := []models.NewsItem{
		{Headline: "Company beats expectations and raises guidance"},
		{Headline: "Shares plunge on weak earnings"},
		{Headline: "Analyst says quarter was in line with forecasts"},
	}
	got := ScoreSentiment(news)
	if got.Total != 3 {
		t.Errorf("Total = %d, want 3", got.Total)
	}
	if got.Positive != 1 || got.Negative != 1 {
		t.Errorf("Positive/Negative = %d/%d, want 1/1", got.Positive, got.Negative)
	}
	if got.Label != SentimentNeutral {
		t.Errorf("Label = %s, want %s", got.Label, SentimentNeutral)
	}
}

func TestScoreSentimentNoNews(t *testing.T) {
	got := ScoreSentiment(nil)
	if got.Label != SentimentNeutral || got.Score != 0 {
		t.Errorf("empty news: got %+v, want neutral zero summary", got)
	}
}
