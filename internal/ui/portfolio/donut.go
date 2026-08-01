package portfolio

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/jkerketta/stocktui/internal/models"
	"github.com/jkerketta/stocktui/internal/ui/theme"
)

// slice is one holding's contribution to the allocation chart.
type slice struct {
	symbol string
	value  float64
	weight float64 // fraction of total, 0..1
	color  lipgloss.Color
}

// buildSlices computes each holding's market value and weight, preferring
// live quotes and falling back to cost basis when a quote is unavailable
// (e.g. offline). Slices are sorted largest-first so the donut and legend
// read in a consistent, glanceable order.
func buildSlices(holdings []models.Holding, quotes map[string]models.Quote) []slice {
	if len(holdings) == 0 {
		return nil
	}

	slices := make([]slice, len(holdings))
	total := 0.0
	for i, h := range holdings {
		price := h.AvgPrice
		if q, ok := quotes[h.Symbol]; ok && q.Price > 0 {
			price = q.Price
		}
		value := h.Shares * price
		slices[i] = slice{symbol: h.Symbol, value: value}
		total += value
	}
	if total <= 0 {
		total = 1
	}

	sort.SliceStable(slices, func(i, j int) bool { return slices[i].value > slices[j].value })
	for i := range slices {
		slices[i].weight = slices[i].value / total
		slices[i].color = theme.ShadeFor(i, len(slices))
	}
	return slices
}

// donutMinLegendWidth is the narrowest a legend column can be and still show
// a symbol and a percentage without wrapping.
const donutMinLegendWidth = 15

// chooseRadius returns the largest donut outer radius that fits within the
// available width (donut + legend side by side) and height, or 0 if even
// the smallest donut would not fit and the caller should fall back to a
// segmented bar instead.
func chooseRadius(availW, availH int) int {
	for r := 8; r >= 3; r-- {
		rows := 2*r + 1
		cols := 4*r + 1
		if rows <= availH && cols+donutMinLegendWidth <= availW {
			return r
		}
	}
	return 0
}

// renderDonutLines rasterizes the allocation donut into a slice of plain
// (unstyled) lines... actually styled per-cell, aspect-corrected so it
// reads as circular in a terminal where character cells are roughly twice
// as tall as they are wide.
func renderDonutLines(slices []slice, outerR int) []string {
	innerR := outerR / 2
	if innerR < 1 {
		innerR = 1
	}

	rows := 2*outerR + 1
	cols := 4*outerR + 1
	cy := outerR
	cx := 2 * outerR

	cum := make([]float64, len(slices)+1)
	for i, s := range slices {
		cum[i+1] = cum[i] + s.weight
	}

	lines := make([]string, rows)
	for r := 0; r < rows; r++ {
		var sb strings.Builder
		dy := float64(r - cy)
		for c := 0; c < cols; c++ {
			dx := float64(c-cx) / 2.0
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist > float64(outerR)+0.5 || dist < float64(innerR)-0.5 {
				sb.WriteString(" ")
				continue
			}

			angle := math.Atan2(dy, dx) / (2 * math.Pi) // -0.5..0.5
			if angle < 0 {
				angle += 1
			}
			angle += 0.25 // rotate so the first slice starts at 12 o'clock
			if angle >= 1 {
				angle -= 1
			}

			idx := sliceIndexFor(cum, angle)
			sb.WriteString(lipgloss.NewStyle().Foreground(slices[idx].color).Render("█"))
		}
		lines[r] = sb.String()
	}
	return lines
}

func sliceIndexFor(cum []float64, v float64) int {
	for i := 0; i < len(cum)-1; i++ {
		if v >= cum[i] && v < cum[i+1] {
			return i
		}
	}
	if len(cum) >= 2 {
		return len(cum) - 2
	}
	return 0
}

// renderLegend draws a compact colored-bullet legend: ● SYMBOL  NN.N%
func renderLegend(slices []slice) string {
	var rows []string
	for _, s := range slices {
		swatch := lipgloss.NewStyle().Foreground(s.color).Render("●")
		label := lipgloss.NewStyle().Foreground(theme.ColorText).Render(fmt.Sprintf(" %-8s", truncate(s.symbol, 8)))
		pct := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(fmt.Sprintf("%5.1f%%", s.weight*100))
		rows = append(rows, swatch+label+pct)
	}
	return lipgloss.JoinVertical(lipgloss.Left, rows...)
}

// renderSegmentedBar draws a single stacked allocation bar for narrow panes
// where a circular donut would not have room to breathe.
func renderSegmentedBar(slices []slice, width int) string {
	if width < 4 {
		width = 4
	}
	var sb strings.Builder
	used := 0
	for i, s := range slices {
		w := int(math.Round(s.weight * float64(width)))
		if i == len(slices)-1 {
			w = width - used
		}
		if w < 1 {
			w = 1
		}
		if used+w > width {
			w = width - used
		}
		if w <= 0 {
			continue
		}
		sb.WriteString(lipgloss.NewStyle().Foreground(s.color).Render(strings.Repeat("█", w)))
		used += w
	}
	return sb.String()
}

// allocationView renders the full allocation visual (chart + legend),
// choosing a circular donut when there's room and gracefully degrading to a
// segmented bar otherwise.
func allocationView(holdings []models.Holding, quotes map[string]models.Quote, availW, availH int) string {
	slices := buildSlices(holdings, quotes)
	if len(slices) == 0 {
		return lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("No holdings yet.")
	}

	legend := renderLegend(slices)

	if r := chooseRadius(availW, availH); r > 0 {
		donutLines := renderDonutLines(slices, r)
		donut := lipgloss.JoinVertical(lipgloss.Center, donutLines...)
		return lipgloss.JoinHorizontal(lipgloss.Center, donut, "   ", legend)
	}

	bar := renderSegmentedBar(slices, max(availW-2, 10))
	return lipgloss.JoinVertical(lipgloss.Left, bar, "", legend)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func clampInt(v, lo, hi int) int {
	return max(lo, min(v, hi))
}
