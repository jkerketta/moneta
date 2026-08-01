package portfolio

import (
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jkerketta/stocktui/internal/ui/theme"
)

// Upper bounds for share/price inputs: anything larger would risk absurd
// values overflowing formatMoney's int64 conversion.
const (
	maxShares = 10_000_000
	maxPrice  = 10_000_000
)

// sellForm is the "Sell" overlay: a single share-count field. Leaving it
// blank (or entering more shares than held) sells the whole position;
// entering a smaller count reduces the position while keeping the average
// cost unchanged.
type sellForm struct {
	input  textinput.Model
	errMsg string
}

func newSellForm() (sellForm, tea.Cmd) {
	ti := textinput.New()
	ti.Placeholder = "shares to sell (blank = all)"
	ti.CharLimit = 12
	ti.Width = 20
	ti.PromptStyle = lipgloss.NewStyle().Foreground(theme.ColorMuted)
	ti.TextStyle = lipgloss.NewStyle().Foreground(theme.ColorText)
	ti.PlaceholderStyle = lipgloss.NewStyle().Foreground(theme.ColorBorder)
	ti.Cursor.Style = lipgloss.NewStyle().Foreground(theme.Current().Accent)
	cmd := ti.Focus()
	return sellForm{input: ti}, cmd
}

// Update reports (form, cmd, soldShares, submitted, cancelled). A submitted
// soldShares of 0 means "sell everything".
func (f sellForm) Update(msg tea.Msg) (sellForm, tea.Cmd, float64, bool, bool) {
	if km, ok := msg.(tea.KeyMsg); ok {
		switch km.String() {
		case "esc", "escape":
			return f, nil, 0, false, true
		case "enter":
			sold, errMsg := f.validate()
			if errMsg != "" {
				f.errMsg = errMsg
				return f, nil, 0, false, false
			}
			f.errMsg = ""
			return f, nil, sold, true, false
		}
	}

	var cmd tea.Cmd
	f.input, cmd = f.input.Update(msg)
	return f, cmd, 0, false, false
}

// validate parses the share count; empty input means "all shares".
func (f sellForm) validate() (float64, string) {
	raw := strings.TrimSpace(f.input.Value())
	if raw == "" {
		return 0, ""
	}
	shares, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(shares) || math.IsInf(shares, 0) || shares <= 0 || shares > maxShares {
		return 0, "Shares must be a positive number"
	}
	return shares, ""
}
