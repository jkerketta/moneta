package data

import (
	"strings"

	"github.com/jkerketta/stocktui/internal/models"
)

// SentimentLabel is a coarse read on prevailing news tone.
type SentimentLabel string

const (
	SentimentBullish SentimentLabel = "Bullish"
	SentimentNeutral SentimentLabel = "Neutral"
	SentimentBearish SentimentLabel = "Bearish"
)

// SentimentSummary is a lightweight sentiment read derived from headline
// keywords. It requires no external sentiment API (Finnhub's is a paid
// tier), so it always works with whatever news headlines are on hand.
type SentimentSummary struct {
	Label    SentimentLabel
	Score    float64 // -1 (very bearish) .. +1 (very bullish)
	Positive int
	Negative int
	Total    int
}

var positiveWords = []string{
	"surge", "soar", "rally", "gain", "gained", "jump", "rise", "rising",
	"beat", "beats", "beating", "record high", "record-high", "upgrade",
	"outperform", "bullish", "growth", "profit", "profits", "strong",
	"boost", "expand", "expansion", "win", "wins", "optimis", "upbeat",
	"breakthrough", "success", "rebound", "recovers", "recovery", "soars",
	"climbs", "climb", "advances", "rockets", "rebounds",
}

var negativeWords = []string{
	"plunge", "crash", "slump", "fall", "falling", "drop", "dropped",
	"decline", "loss", "losses", "miss", "misses", "downgrade",
	"underperform", "bearish", "recession", "cut", "cuts", "weak",
	"weakness", "sell-off", "selloff", "lawsuit", "investigation", "fraud",
	"bankrupt", "bankruptcy", "layoff", "layoffs", "warns", "warning",
	"concern", "concerns", "risk", "fear", "fears", "volatile", "volatility",
	"tumbles", "slides", "sinks", "plummets", "slashed",
}

func scoreHeadline(headline string) int {
	lower := strings.ToLower(headline)
	score := 0
	for _, w := range positiveWords {
		if strings.Contains(lower, w) {
			score++
		}
	}
	for _, w := range negativeWords {
		if strings.Contains(lower, w) {
			score--
		}
	}
	return score
}

func labelFor(score float64) SentimentLabel {
	switch {
	case score > 0.15:
		return SentimentBullish
	case score < -0.15:
		return SentimentBearish
	default:
		return SentimentNeutral
	}
}

// ScoreSentiment derives an overall sentiment read across a batch of
// headlines using a keyword lexicon.
func ScoreSentiment(news []models.NewsItem) SentimentSummary {
	var pos, neg int
	for _, n := range news {
		switch s := scoreHeadline(n.Headline); {
		case s > 0:
			pos++
		case s < 0:
			neg++
		}
	}

	total := len(news)
	summary := SentimentSummary{Positive: pos, Negative: neg, Total: total}
	if total == 0 {
		summary.Label = SentimentNeutral
		return summary
	}
	summary.Score = float64(pos-neg) / float64(total)
	summary.Label = labelFor(summary.Score)
	return summary
}

// ScoreSentimentBySymbol groups headlines by their related ticker and scores
// each group independently.
func ScoreSentimentBySymbol(news []models.NewsItem) map[string]SentimentSummary {
	bySymbol := make(map[string][]models.NewsItem)
	for _, n := range news {
		bySymbol[n.Related] = append(bySymbol[n.Related], n)
	}

	result := make(map[string]SentimentSummary, len(bySymbol))
	for sym, items := range bySymbol {
		result[sym] = ScoreSentiment(items)
	}
	return result
}
