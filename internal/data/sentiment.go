package data

import (
	"regexp"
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

// The lexicon is matched on word boundaries, so "cut" never matches
// "executive", "miss" never matches "dismiss", and "win" never matches
// "twin" or "window". Hyphenated variants ("sell-off", "record-high") are
// matched against their space-normalized form; headlines are normalized the
// same way before scoring.
var positiveWords = []string{
	"surge", "surges", "surged", "soar", "soars", "soared", "rally",
	"rallies", "rallied", "gain", "gains", "gained", "jump", "jumps",
	"jumped", "rise", "rises", "rising", "rose", "beat", "beats", "beating",
	"record high", "record highs", "record-high", "upgrade", "upgrades",
	"upgraded", "outperform", "bull", "bullish", "growth", "profit",
	"profits", "profitable", "strong", "stronger", "boost", "boosts",
	"boosted", "expand", "expands", "expansion", "win", "wins", "won",
	"winning", "optimistic", "optimism", "upbeat", "breakthrough",
	"success", "successful", "rebound", "rebounds", "rebounded", "recover",
	"recovers", "recovery", "recovering", "climb", "climbs", "climbed",
	"advance", "advances", "advanced", "rocket", "rockets", "rocketed",
}

var negativeWords = []string{
	"plunge", "plunges", "plunged", "crash", "crashes", "crashed",
	"slump", "slumps", "slumped", "fall", "falls", "falling", "fell",
	"drop", "drops", "dropped", "decline", "declines", "declined", "loss",
	"losses", "lost", "miss", "misses", "missed", "missing", "downgrade",
	"downgrades", "downgraded", "underperform", "bear", "bearish",
	"recession", "cut", "cuts", "cutting", "weak", "weakness", "weaker",
	"sell off", "sell-off", "selloff", "lawsuit", "lawsuits",
	"investigation", "investigations", "fraud", "bankrupt", "bankruptcy",
	"layoff", "layoffs", "warn", "warns", "warning", "warnings", "concern",
	"concerns", "concerned", "risk", "risks", "risky", "fear", "fears",
	"volatile", "volatility", "tumble", "tumbles", "tumbled", "slide",
	"slides", "slid", "sink", "sinks", "sank", "plummet", "plummets",
	"plummeted", "slash", "slashes", "slashed",
}

var (
	positiveRe = compileSentimentRe(positiveWords)
	negativeRe = compileSentimentRe(negativeWords)
)

// compileSentimentRe builds a word-boundary regexp from a lexicon. Words are
// normalized so hyphenated variants ("sell-off") become their space form
// ("sell off"), matching the headline normalization applied before scoring.
func compileSentimentRe(words []string) *regexp.Regexp {
	parts := make([]string, len(words))
	for i, w := range words {
		parts[i] = regexp.QuoteMeta(strings.ReplaceAll(w, "-", " "))
	}
	return regexp.MustCompile(`\b(?:` + strings.Join(parts, "|") + `)\b`)
}

// countMatches returns how many distinct lexicon words appear in s.
func countMatches(re *regexp.Regexp, s string) int {
	seen := make(map[string]bool)
	for _, m := range re.FindAllString(s, -1) {
		seen[m] = true
	}
	return len(seen)
}

func scoreHeadline(headline string) int {
	lower := strings.ReplaceAll(strings.ToLower(headline), "-", " ")
	return countMatches(positiveRe, lower) - countMatches(negativeRe, lower)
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
