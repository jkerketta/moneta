package portfolio

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jkerketta/stocktui/internal/models"
)

// newTestModel returns a portfolio model whose saves are refused (via a
// simulated load error) so tests never touch portfolio.yaml on disk.
func newTestModel() Model {
	m := New()
	m.LoadErr = errors.New("test: no portfolio file")
	return m
}

func TestMergeOrAppendHolding(t *testing.T) {
	holdings := []models.Holding{{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"}}

	got, notice := mergeOrAppendHolding(holdings, models.Holding{Symbol: "MSFT", Shares: 5, AvgPrice: 50, Currency: "USD"})
	if len(got) != 2 {
		t.Fatalf("new symbol: len = %d, want 2", len(got))
	}
	if notice != "" {
		t.Errorf("new symbol: notice = %q, want empty", notice)
	}

	got, notice = mergeOrAppendHolding(got, models.Holding{Symbol: "aapl", Shares: 30, AvgPrice: 200, Currency: "CAD"})
	if len(got) != 2 {
		t.Fatalf("existing symbol: len = %d, want 2", len(got))
	}

	var merged models.Holding
	for _, h := range got {
		if strings.EqualFold(h.Symbol, "AAPL") {
			merged = h
		}
	}
	if merged.Symbol != "AAPL" {
		t.Errorf("symbol = %q, want first-seen spelling", merged.Symbol)
	}
	if merged.Shares != 40 {
		t.Errorf("shares = %v, want 40", merged.Shares)
	}
	if want := (10*100 + 30*200) / 40.0; merged.AvgPrice != want {
		t.Errorf("avg = %v, want %v", merged.AvgPrice, want)
	}
	if merged.Currency != "USD" {
		t.Errorf("currency = %q, want existing USD", merged.Currency)
	}
	if !strings.Contains(notice, "Merged AAPL") || !strings.Contains(notice, "10.00 → 40.00") {
		t.Errorf("notice = %q, want merge description", notice)
	}
}

func TestSellFormPartialSell(t *testing.T) {
	m := newTestModel()
	m.Holdings = []models.Holding{{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"}}
	m.selectedIdx = 0
	m.mode = modeSell
	form, _ := newSellForm()
	form.input.SetValue("4")
	m.sellForm = form

	updated, cmd := m.updateSellForm(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Error("expected a refresh cmd after selling")
	}
	if updated.mode != modeBrowse {
		t.Errorf("mode = %v, want browse", updated.mode)
	}
	h := updated.Holdings[0]
	if h.Shares != 6 {
		t.Errorf("shares = %v, want 6", h.Shares)
	}
	if h.AvgPrice != 100 {
		t.Errorf("avg = %v, want unchanged 100", h.AvgPrice)
	}
	if !strings.Contains(updated.notice, "Sold 4.00 AAPL") {
		t.Errorf("notice = %q", updated.notice)
	}
}

func TestSellFormFullRemoval(t *testing.T) {
	m := newTestModel()
	m.Holdings = []models.Holding{{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"}}
	m.selectedIdx = 0
	m.mode = modeSell
	form, _ := newSellForm() // blank input = sell all
	m.sellForm = form

	updated, _ := m.updateSellForm(tea.KeyMsg{Type: tea.KeyEnter})
	if len(updated.Holdings) != 0 {
		t.Errorf("holdings len = %d, want 0", len(updated.Holdings))
	}
	if !strings.Contains(updated.notice, "position removed") {
		t.Errorf("notice = %q", updated.notice)
	}
}

func TestSellFormOverSellingRemoves(t *testing.T) {
	m := newTestModel()
	m.Holdings = []models.Holding{{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"}}
	m.selectedIdx = 0
	m.mode = modeSell
	form, _ := newSellForm()
	form.input.SetValue("999")
	m.sellForm = form

	updated, _ := m.updateSellForm(tea.KeyMsg{Type: tea.KeyEnter})
	if len(updated.Holdings) != 0 {
		t.Errorf("holdings len = %d, want 0", len(updated.Holdings))
	}
}

func TestSellFormRejectsInvalid(t *testing.T) {
	m := newTestModel()
	m.Holdings = []models.Holding{{Symbol: "AAPL", Shares: 10, AvgPrice: 100, Currency: "USD"}}
	m.selectedIdx = 0
	m.mode = modeSell
	form, _ := newSellForm()
	form.input.SetValue("NaN")
	m.sellForm = form

	updated, _ := m.updateSellForm(tea.KeyMsg{Type: tea.KeyEnter})
	if updated.mode != modeSell {
		t.Errorf("mode = %v, want sell (invalid input stays)", updated.mode)
	}
	if updated.sellForm.errMsg == "" {
		t.Error("expected an error message for NaN shares")
	}
	if len(updated.Holdings) != 1 {
		t.Errorf("holdings len = %d, want 1 (unchanged)", len(updated.Holdings))
	}
}

func TestPositionsTableShowsSharesColumn(t *testing.T) {
	m := newTestModel()
	m.Holdings = []models.Holding{
		{Symbol: "AAPL", Shares: 12.5, AvgPrice: 100, Currency: "USD"},
		{Symbol: "MSFT", Shares: 40, AvgPrice: 300, Currency: "USD"},
	}
	m.quotes = map[string]models.Quote{
		"AAPL": {Symbol: "AAPL", Price: 110, ChangePct: 3},
		"MSFT": {Symbol: "MSFT", Price: 320, ChangePct: -1},
	}
	m.Width, m.Height = 120, 40

	rows, _ := m.computePositions()
	if len(rows) != 2 {
		t.Fatalf("rows len = %d, want 2", len(rows))
	}
	if rows[0].shares != 12.5 || rows[1].shares != 40 {
		t.Errorf("shares not populated: %+v", rows)
	}

	view := m.positionsTableView(rows)
	if !strings.Contains(view, "SHARES") {
		t.Errorf("table header missing SHARES column:\n%s", view)
	}
	if !strings.Contains(view, "SYMBOL") {
		t.Errorf("table header missing SYMBOL column:\n%s", view)
	}
	if !strings.Contains(view, "12.50") {
		t.Errorf("table missing AAPL share count 12.50:\n%s", view)
	}
	if !strings.Contains(view, "40.00") {
		t.Errorf("table missing MSFT share count 40.00:\n%s", view)
	}
}
