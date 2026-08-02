package portfolio

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jkerketta/stocktui/internal/models"
)

func keyRunes(s string) []tea.Msg {
	var msgs []tea.Msg
	for _, r := range s {
		msgs = append(msgs, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return msgs
}

func TestAddFlowKeySequence(t *testing.T) {
	m := New()
	m.LoadErr = errors.New("test: no save")
	m.Holdings = []models.Holding{{Symbol: "GOOGL", Shares: 5, AvgPrice: 180, Currency: "USD"}}
	m.Width, m.Height = 120, 40

	// enter on home-equivalent: we drive portfolio model directly
	// a → open add form
	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.mode != modeAdd {
		t.Fatalf("mode = %v, want modeAdd", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected focus cmd from newAddForm")
	}
	for _, msg := range keyRunes("AAPL") {
		m, cmd = m.Update(msg)
	}
	t.Logf("ticker value after typing: %q", m.form.inputs[fieldTicker].Value())
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, msg := range keyRunes("10") {
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, msg := range keyRunes("100") {
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // -> currency
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // submit
	if m.mode != modeBrowse {
		t.Fatalf("mode = %v, want browse after submit", m.mode)
	}
	if len(m.Holdings) != 2 {
		t.Fatalf("holdings len = %d, want 2 (GOOGL + AAPL)", len(m.Holdings))
	}
	var aapl *models.Holding
	for i := range m.Holdings {
		if m.Holdings[i].Symbol == "AAPL" {
			aapl = &m.Holdings[i]
		}
	}
	if aapl == nil {
		t.Fatal("AAPL not found in holdings")
	}
	if aapl.Shares != 10 || aapl.AvgPrice != 100 {
		t.Errorf("AAPL = %+v, want 10 @ 100", aapl)
	}
}

// TestAddFlowMergesExisting drives the real add-form key sequence when the
// entered ticker already exists, proving the "add to existing position"
// path recomputes the weighted average in place instead of appending a
// duplicate position.
func TestAddFlowMergesExisting(t *testing.T) {
	m := New()
	m.LoadErr = errors.New("test: no save")
	m.Holdings = []models.Holding{{Symbol: "GOOGL", Shares: 5, AvgPrice: 180, Currency: "USD"}}
	m.Width, m.Height = 120, 40

	m, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.mode != modeAdd {
		t.Fatalf("mode = %v, want modeAdd", m.mode)
	}
	if cmd == nil {
		t.Fatal("expected focus cmd from newAddForm")
	}
	for _, msg := range keyRunes("googl") { // lowercase, must still match
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, msg := range keyRunes("10") {
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	for _, msg := range keyRunes("200") {
		m, _ = m.Update(msg)
	}
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // -> currency
	m, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter}) // submit

	if m.mode != modeBrowse {
		t.Fatalf("mode = %v, want browse after submit", m.mode)
	}
	if len(m.Holdings) != 1 {
		t.Fatalf("holdings len = %d, want 1 (merged, not duplicated)", len(m.Holdings))
	}
	h := m.Holdings[0]
	if h.Symbol != "GOOGL" {
		t.Errorf("symbol = %q, want first-seen spelling GOOGL", h.Symbol)
	}
	if h.Shares != 15 {
		t.Errorf("shares = %v, want 15 (5 + 10)", h.Shares)
	}
	if want := (5*180 + 10*200) / 15.0; h.AvgPrice != want {
		t.Errorf("avg = %v, want weighted %v", h.AvgPrice, want)
	}
	if h.Currency != "USD" {
		t.Errorf("currency = %q, want existing USD", h.Currency)
	}
	if !strings.Contains(m.notice, "Merged GOOGL") {
		t.Errorf("notice = %q, want merge description", m.notice)
	}
}
