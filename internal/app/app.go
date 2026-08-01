package app

import (
	"fmt"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/jkerketta/stocktui/internal/data"
	"github.com/jkerketta/stocktui/internal/models"
	"github.com/jkerketta/stocktui/internal/ui/home"
	"github.com/jkerketta/stocktui/internal/ui/portfolio"
	"github.com/jkerketta/stocktui/internal/ui/theme"
)

type screen int

const (
	screenHome screen = iota
	screenPortfolio
)

type AppModel struct {
	screen    screen
	home      home.Model
	portfolio portfolio.Model
	width     int
	height    int
}

func New() *AppModel {
	theme.LoadTheme()

	m := &AppModel{
		screen:    screenHome,
		home:      home.New(),
		portfolio: portfolio.New(),
	}
	m.loadPortfolio()
	return m
}

func (m *AppModel) Init() tea.Cmd {
	// Fetch live quotes as soon as the app opens so P&L is ready by the
	// time the user opens View Portfolio.
	var marketCmd tea.Cmd
	m.portfolio, marketCmd = m.portfolio.RefreshMarketData()
	return tea.Batch(tea.EnterAltScreen, m.home.Init(), marketCmd)
}

func (m *AppModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Window size changes must reach every screen's model immediately, not
	// just the currently active one - otherwise a screen sized only on
	// first visit (like the portfolio hub's chart overlay) stays 0x0 until
	// a resize happens to occur after navigating to it.
	if wm, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = wm.Width
		m.height = wm.Height
		m.home, _ = m.home.Update(msg)
		var pcmd tea.Cmd
		m.portfolio, pcmd = m.portfolio.Update(msg)
		return m, pcmd
	}

	// Apply quote/news results even while still on the home screen so the
	// startup RefreshMarketData() is not dropped.
	if updated, cmd, handled := m.portfolio.HandleAsyncMsg(msg); handled {
		m.portfolio = updated
		return m, cmd
	}

	var cmd tea.Cmd

	switch m.screen {
	case screenHome:
		m.home, cmd = m.home.Update(msg)
		// Check if user selected a menu item
		if km, ok := msg.(tea.KeyMsg); ok && km.String() == "enter" {
			switch m.home.Selected() {
			case "View Portfolio":
				m.screen = screenPortfolio
				m.loadPortfolio()
				var marketCmd tea.Cmd
				m.portfolio, marketCmd = m.portfolio.RefreshMarketData()
				return m, marketCmd
			case "Quit":
				return m, tea.Quit
			}
		}
		return m, cmd

	case screenPortfolio:
		// Capture InForm() before delegating: closing an overlay (chart,
		// add, remove) also flips InForm() false on the very same Esc
		// keypress, so checking afterward would make one Esc both close
		// the overlay AND immediately pop back to Home. Only navigate
		// home when Esc was pressed while already browsing.
		wasInForm := m.portfolio.InForm()
		m.portfolio, cmd = m.portfolio.Update(msg)
		if km, ok := msg.(tea.KeyMsg); ok && (km.String() == "escape" || km.String() == "esc") && !wasInForm {
			m.savePortfolio()
			if m.portfolio.SaveErr != nil {
				// Stay on the portfolio screen so the failed save is
				// visible instead of being silently discarded.
				return m, nil
			}
			m.portfolio.CancelFetches()
			m.screen = screenHome
			return m, nil
		}
		return m, cmd
	}

	return m, cmd
}

func (m *AppModel) View() string {
	switch m.screen {
	case screenPortfolio:
		return m.portfolio.View()
	default:
		return m.home.View()
	}
}

// loadPortfolio reads the portfolio file into the portfolio model. Parse
// errors are surfaced on the model (the portfolio screen renders them)
// instead of being swallowed into a silent empty portfolio.
func (m *AppModel) loadPortfolio() {
	p, err := data.LoadPortfolio(data.PortfolioPath)
	if err != nil {
		m.portfolio.LoadErr = fmt.Errorf("%s: %w", data.PortfolioPath, err)
		m.portfolio.Holdings = nil
		return
	}
	m.portfolio.LoadErr = nil
	m.portfolio.Holdings = models.MergeHoldings(p.Holdings)
}

// savePortfolio persists the portfolio. It refuses to write over a file
// whose contents failed to parse, and surfaces write failures on the model
// instead of discarding them.
func (m *AppModel) savePortfolio() {
	if m.portfolio.LoadErr != nil {
		m.portfolio.SaveErr = fmt.Errorf("not saving: %s could not be parsed", data.PortfolioPath)
		return
	}
	p := &models.Portfolio{Holdings: m.portfolio.Holdings}
	if err := data.SavePortfolio(data.PortfolioPath, p); err != nil {
		m.portfolio.SaveErr = err
		return
	}
	m.portfolio.SaveErr = nil
}

func (m *AppModel) Close() {}
