package portfolio

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/jkerketta/stocktui/internal/data"
	"github.com/jkerketta/stocktui/internal/models"
	"github.com/jkerketta/stocktui/internal/ui/chart"
	"github.com/jkerketta/stocktui/internal/ui/theme"
)

type mode int

const (
	modeBrowse mode = iota
	modeAdd
	modeSell
	modeChart
	modeNewsDetail
	modeHelp
)

// marketSignals are the broad-market tickers whose news fills the Market
// Pulse side panel — S&P 500, Dow, NASDAQ, Crude Oil, Gold.
var marketSignals = []string{"^GSPC", "^DJI", "^IXIC", "CL=F", "GC=F"}

// Model is the consolidated portfolio hub: allocation donut + positions on
// the left, and a sentiment/alerts/news window on the right. Adding a
// position and viewing a ticker's price history both open as small
// centered overlays rather than separate screens.
type Model struct {
	Holdings    []models.Holding
	Chart       chart.Model
	provider    *data.Yahoo
	mode        mode
	selectedIdx int

	// LoadErr is set when portfolio.yaml fails to parse; while set, saves
	// are refused so the file is never overwritten with an empty portfolio.
	// SaveErr surfaces failed writes in the UI.
	LoadErr error
	SaveErr error

	// rateLimited is set when a Yahoo 429 surfaces; the UI shows it and
	// quotes are retried automatically after rateLimitRetry.
	rateLimited    bool
	rateLimitRetry time.Duration

	quotes        map[string]models.Quote
	quotesLoading bool

	news        []models.NewsItem
	newsLoading bool
	newsErr     string
	newsPage    int
	sentiment   data.SentimentSummary

	marketQuotes map[string]models.Quote

	tickerNews        []models.NewsItem
	tickerNewsLoading bool
	tickerNewsErr     string
	tickerNewsScroll  int

	form     addForm
	sellForm sellForm

	// notice is a transient status line (e.g. "Merged AAPL: 10 → 25
	// shares") shown under the portfolio body until the next action.
	notice string

	chartSymbol string
	chartRange  models.TimeRange

	// cancelFetch aborts the in-flight history request, and chartGen tags
	// each request so a slow response can never overwrite a newer
	// selection: historyMsg is dropped unless its gen matches chartGen.
	cancelFetch func()
	chartGen    uint64

	Width  int
	Height int
}

func New() Model {
	return Model{
		Chart:        chart.New(),
		provider:     data.NewYahoo(),
		quotes:       make(map[string]models.Quote),
		marketQuotes: make(map[string]models.Quote),
		chartRange:   models.Range24H,
	}
}

// InForm reports whether the hub is currently showing a modal/overlay
// (add form, sell form, or chart), so the parent app knows not to treat Esc
// as "navigate back to the home screen".
func (m Model) InForm() bool {
	return m.mode != modeBrowse
}

func (m Model) Init() tea.Cmd {
	_, cmd := m.RefreshMarketData()
	return cmd
}

// CancelFetches aborts any in-flight history request. Safe to call when
// closing the chart overlay, refreshing, or leaving the portfolio screen.
func (m Model) CancelFetches() {
	if m.cancelFetch != nil {
		m.cancelFetch()
	}
}

// RefreshMarketData kicks off live quotes for holdings + market data for the
// side panel. Safe to call at app startup and again when entering the
// portfolio screen.
func (m Model) RefreshMarketData() (Model, tea.Cmd) {
	m.CancelFetches()
	m.quotesLoading = len(m.Holdings) > 0
	m.newsLoading = true
	return m, tea.Batch(m.fetchQuotes(), m.fetchNews(), m.fetchMarketQuotes())
}

// HandleAsyncMsg applies quote/news/history results even when the portfolio
// screen is not active (e.g. startup fetch while still on the home screen).
// Returns handled=false for unrelated messages so the caller can keep routing.
func (m Model) HandleAsyncMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg.(type) {
	case quotesMsg, newsMsg, historyMsg, tickerNewsMsg, marketQuotesMsg, rateLimitRetryMsg:
		m, cmd := m.Update(msg)
		return m, cmd, true
	default:
		return m, nil, false
	}
}

func (m Model) symbols() []string {
	out := make([]string, len(m.Holdings))
	for i, h := range m.Holdings {
		out[i] = h.Symbol
	}
	return out
}

type quotesMsg struct {
	quotes []models.Quote
	err    error
}

type newsMsg struct {
	news []models.NewsItem
	err  error
}

type marketQuotesMsg struct {
	quotes []models.Quote
	err    error
}

type tickerNewsMsg struct {
	symbol string
	news   []models.NewsItem
	err    error
}

type historyMsg struct {
	symbol string
	tr     models.TimeRange
	gen    uint64
	data   []models.Candle
	err    error
}

// rateLimitRetryMsg fires after a 429 backoff delay to re-fetch quotes.
type rateLimitRetryMsg struct{}

// rateLimitOf reports the retry-after duration when err is a Yahoo
// rate-limit response.
func rateLimitOf(err error) (time.Duration, bool) {
	var rl *data.RateLimitError
	if err != nil && errors.As(err, &rl) {
		return rl.RetryAfter, true
	}
	return 0, false
}

func (m Model) fetchQuotes() tea.Cmd {
	symbols := m.symbols()
	if len(symbols) == 0 {
		return nil
	}
	provider := m.provider
	return func() tea.Msg {
		quotes, err := provider.GetQuotes(symbols)
		return quotesMsg{quotes: quotes, err: err}
	}
}

func (m Model) fetchNews() tea.Cmd {
	provider := m.provider
	return func() tea.Msg {
		news, err := provider.FetchAllNews(marketSignals)
		return newsMsg{news: news, err: err}
	}
}

func (m Model) fetchMarketQuotes() tea.Cmd {
	provider := m.provider
	return func() tea.Msg {
		quotes, err := provider.GetQuotes(marketSignals)
		return marketQuotesMsg{quotes: quotes, err: err}
	}
}

func (m Model) fetchTickerNews(symbol string) tea.Cmd {
	provider := m.provider
	return func() tea.Msg {
		news, err := provider.FetchNews(symbol, 10)
		return tickerNewsMsg{symbol: symbol, news: news, err: err}
	}
}

// startHistoryFetch cancels any in-flight history request, bumps the
// generation tag, and issues a new one for the current symbol/range.
func (m Model) startHistoryFetch(ctx context.Context) (Model, tea.Cmd) {
	m.CancelFetches()
	m.chartGen++
	ctx, cancel := context.WithCancel(ctx)
	m.cancelFetch = cancel
	m.Chart.SetLoading(true)
	return m, m.fetchHistory(ctx, m.chartSymbol, m.chartRange, m.chartGen)
}

func (m Model) fetchHistory(ctx context.Context, symbol string, tr models.TimeRange, gen uint64) tea.Cmd {
	provider := m.provider
	return func() tea.Msg {
		candles, err := provider.GetHistoryCtx(ctx, symbol, tr)
		return historyMsg{symbol: symbol, tr: tr, gen: gen, data: candles, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.Width = msg.Width
		m.Height = msg.Height
		chartW := clampInt(m.Width-8, 20, 96)
		chartH := clampInt(m.Height-8, 10, 34)
		m.Chart.SetSize(chartW, chartH)
		return m, nil

	case tea.KeyMsg:
		switch m.mode {
		case modeAdd:
			return m.updateAddForm(msg)
		case modeSell:
			return m.updateSellForm(msg)
		case modeChart:
			return m.updateChartOverlay(msg)
		case modeNewsDetail:
			return m.updateNewsDetail(msg)
		case modeHelp:
			return m.updateHelp(msg)
		default:
			return m.updateBrowse(msg)
		}

	case quotesMsg:
		m.quotesLoading = false
		if msg.err != nil {
			if retry, ok := rateLimitOf(msg.err); ok {
				m.rateLimited = true
				m.rateLimitRetry = retry
				return m, tea.Tick(retry, func(time.Time) tea.Msg { return rateLimitRetryMsg{} })
			}
		} else {
			m.rateLimited = false
			for _, q := range msg.quotes {
				m.quotes[q.Symbol] = q
			}
		}
		return m, nil

	case marketQuotesMsg:
		if msg.err != nil {
			if retry, ok := rateLimitOf(msg.err); ok {
				m.rateLimited = true
				m.rateLimitRetry = retry
			}
		} else {
			for _, q := range msg.quotes {
				m.marketQuotes[q.Symbol] = q
			}
		}
		return m, nil

	case newsMsg:
		m.newsLoading = false
		if msg.err != nil {
			if retry, ok := rateLimitOf(msg.err); ok {
				m.rateLimited = true
				m.rateLimitRetry = retry
			}
			m.newsErr = msg.err.Error()
		} else {
			m.news = msg.news
			m.newsErr = ""
			m.newsPage = 0
			sort.Slice(m.news, func(i, j int) bool { return m.news[i].Datetime > m.news[j].Datetime })
			m.sentiment = data.ScoreSentiment(m.news)
		}
		return m, nil

	case tickerNewsMsg:
		m.tickerNewsLoading = false
		if msg.err != nil {
			if retry, ok := rateLimitOf(msg.err); ok {
				m.rateLimited = true
				m.rateLimitRetry = retry
			}
			m.tickerNewsErr = msg.err.Error()
		} else {
			m.tickerNews = msg.news
			m.tickerNewsErr = ""
			m.tickerNewsScroll = 0
			sort.Slice(m.tickerNews, func(i, j int) bool { return m.tickerNews[i].Datetime > m.tickerNews[j].Datetime })
		}
		return m, nil

	case historyMsg:
		// Drop responses that no longer match the current selection:
		// the symbol/range guard rejects results for a different request,
		// and the generation tag rejects slow responses that lost a race
		// against a newer fetch of the same symbol+range.
		if m.mode == modeChart && msg.symbol == m.chartSymbol && msg.tr == m.chartRange && msg.gen == m.chartGen {
			if msg.err != nil {
				if retry, ok := rateLimitOf(msg.err); ok {
					m.Chart.SetStale(retry)
				} else {
					m.Chart.SetError(msg.err)
				}
			} else {
				m.Chart.SetData(msg.symbol, msg.tr, msg.data)
			}
		}
		return m, nil

	case rateLimitRetryMsg:
		m.rateLimited = false
		return m, m.fetchQuotes()
	}

	// Anything else (e.g. text-input cursor blink ticks) goes to whichever
	// sub-component currently owns keyboard focus.
	if m.mode == modeAdd {
		var cmd tea.Cmd
		m.form, cmd, _, _ = m.form.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.Chart, cmd = m.Chart.Update(msg)
	return m, cmd
}

func (m Model) updateBrowse(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "escape", "esc":
		return m, nil // parent app handles navigating back home

	case "q", "ctrl+c":
		return m, tea.Quit

	case "a":
		form, cmd := newAddForm()
		m.mode = modeAdd
		m.form = form
		return m, cmd

	case "d":
		if len(m.Holdings) > 0 {
			m.mode = modeSell
			form, cmd := newSellForm()
			m.sellForm = form
			return m, cmd
		}
		return m, nil

	case "j", "down":
		if m.selectedIdx < len(m.Holdings)-1 {
			m.selectedIdx++
		}
		return m, nil

	case "k", "up":
		if m.selectedIdx > 0 {
			m.selectedIdx--
		}
		return m, nil

	case "left":
		if m.newsPage > 0 {
			m.newsPage--
		}
		return m, nil

	case "right":
		m.newsPage++
		return m, nil

	case "enter":
		if len(m.Holdings) == 0 {
			return m, nil
		}
		sym := m.Holdings[m.selectedIdx].Symbol
		m.mode = modeChart
		m.chartSymbol = sym
		m.chartRange = models.Range24H
		return m.startHistoryFetch(context.Background())

	case "?":
		m.mode = modeHelp
		return m, nil

	case "n":
		if len(m.Holdings) == 0 {
			return m, nil
		}
		sym := m.Holdings[m.selectedIdx].Symbol
		m.mode = modeNewsDetail
		m.tickerNewsLoading = true
		m.tickerNews = nil
		m.tickerNewsErr = ""
		m.tickerNewsScroll = 0
		return m, m.fetchTickerNews(sym)

	case "r":
		return m.RefreshMarketData()
	}
	return m, nil
}

func (m Model) updateAddForm(msg tea.KeyMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	var submitted, cancelled bool
	m.form, cmd, submitted, cancelled = m.form.Update(msg)

	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if submitted {
		h, ok := m.form.validate()
		if ok {
			m.Holdings, m.notice = mergeOrAppendHolding(m.Holdings, h)
			m.savePortfolio()
			m.mode = modeBrowse
			return m.RefreshMarketData()
		}
	}
	return m, cmd
}

// mergeOrAppendHolding adds h to holdings: an existing position with the
// same symbol is merged using a weighted average cost, otherwise h is
// appended. It returns the notice text describing a merge (empty for a new
// position).
func mergeOrAppendHolding(holdings []models.Holding, h models.Holding) ([]models.Holding, string) {
	for i := range holdings {
		if !strings.EqualFold(strings.TrimSpace(holdings[i].Symbol), strings.TrimSpace(h.Symbol)) {
			continue
		}
		old := holdings[i]
		total := old.Shares + h.Shares
		newAvg := (old.Shares*old.AvgPrice + h.Shares*h.AvgPrice) / total
		holdings[i].Shares = total
		holdings[i].AvgPrice = newAvg
		cur := h.Currency
		if cur == "" {
			cur = old.Currency
		}
		return holdings, fmt.Sprintf("Merged %s: %.2f → %.2f shares, avg %s → %s",
			old.Symbol, old.Shares, total, formatMoney(old.AvgPrice, cur), formatMoney(newAvg, cur))
	}
	return append(holdings, h), ""
}

func (m Model) updateSellForm(msg tea.KeyMsg) (Model, tea.Cmd) {
	var cmd tea.Cmd
	var sold float64
	var submitted, cancelled bool
	m.sellForm, cmd, sold, submitted, cancelled = m.sellForm.Update(msg)

	if cancelled {
		m.mode = modeBrowse
		return m, nil
	}
	if submitted {
		if m.selectedIdx >= 0 && m.selectedIdx < len(m.Holdings) {
			pos := &m.Holdings[m.selectedIdx]
			if sold == 0 || sold >= pos.Shares {
				removed := pos.Symbol
				removedShares := pos.Shares
				m.Holdings = append(m.Holdings[:m.selectedIdx], m.Holdings[m.selectedIdx+1:]...)
				delete(m.quotes, removed)
				if m.selectedIdx >= len(m.Holdings) && m.selectedIdx > 0 {
					m.selectedIdx--
				}
				m.notice = fmt.Sprintf("Sold all %.2f %s — position removed", removedShares, removed)
			} else {
				cur := pos.Currency
				if cur == "" {
					cur = detectCurrency(pos.Symbol)
				}
				pos.Shares -= sold
				m.notice = fmt.Sprintf("Sold %.2f %s — %.2f shares remain @ avg %s",
					sold, pos.Symbol, pos.Shares, formatMoney(pos.AvgPrice, cur))
			}
			m.savePortfolio()
		}
		m.mode = modeBrowse
		return m.RefreshMarketData()
	}
	return m, cmd
}

func (m Model) updateChartOverlay(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "escape", "esc", "enter", "q":
		m.CancelFetches()
		m.mode = modeBrowse
		return m, nil
	case "tab":
		m.Chart.CycleChartType()
		return m, nil
	case "1":
		m.chartRange = models.Range1H
	case "2":
		m.chartRange = models.Range24H
	case "3":
		m.chartRange = models.Range7D
	case "4":
		m.chartRange = models.Range30D
	default:
		return m, nil
	}
	return m.startHistoryFetch(context.Background())
}

func (m Model) updateNewsDetail(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "escape", "esc", "n":
		m.mode = modeBrowse
		return m, nil
	case "left":
		if m.tickerNewsScroll > 0 {
			m.tickerNewsScroll--
		}
		return m, nil
	case "right":
		if m.tickerNewsScroll < len(m.tickerNews)-1 {
			m.tickerNewsScroll++
		}
		return m, nil
	}
	return m, nil
}

func (m Model) updateHelp(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "?", "escape", "esc", "enter":
		m.mode = modeBrowse
		return m, nil
	}
	return m, nil
}

func (m Model) helpView() string {
	type entry struct {
		key    string
		action string
	}
	entries := []entry{
		{"↑↓ / jk", "Select holding"},
		{"↵", "Chart (selected holding)"},
		{"n", "News detail (selected)"},
		{"a / d", "Add / sell position"},
		{"s / S", "Cycle sort / direction"},
		{"← →", "Browse market news"},
		{"r", "Refresh data"},
		{"?", "Toggle help"},
		{"Esc", "Back / close"},
		{"q", "Quit"},
	}

	var rows []string
	for _, e := range entries {
		k := lipgloss.NewStyle().Foreground(theme.Current().Accent).Bold(true).Render(fmt.Sprintf("%-11s", e.key))
		a := lipgloss.NewStyle().Foreground(theme.ColorText).Render(e.action)
		rows = append(rows, "  "+k+a)
	}
	body := lipgloss.JoinVertical(lipgloss.Left, rows...)

	title := lipgloss.NewStyle().Foreground(theme.Current().Accent).Bold(true).Render("Keyboard Shortcuts")
	hint := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("?  Esc  ↵  Close help")

	content := lipgloss.JoinVertical(lipgloss.Center, title, "", body, "", hint)
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current().Accent).
		Padding(1, 3).
		Render(content)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

// savePortfolio persists holdings, refusing to write over a file that
// failed to parse and storing write errors for the UI to surface.
func (m *Model) savePortfolio() {
	if m.LoadErr != nil {
		m.SaveErr = fmt.Errorf("not saving: %s could not be parsed", data.PortfolioPath)
		return
	}
	p := &models.Portfolio{Holdings: m.Holdings}
	if err := data.SavePortfolio(data.PortfolioPath, p); err != nil {
		m.SaveErr = err
		return
	}
	m.SaveErr = nil
}

// positionRow is one holding's derived, display-ready metrics.
type positionRow struct {
	symbol   string
	shares   float64
	price    float64
	hasQuote bool
	value    float64
	weight   float64
	plPct    float64
	hasPL    bool
	currency string
}

func (m Model) computePositions() (rows []positionRow, totalValue float64) {
	for _, h := range m.Holdings {
		price := h.AvgPrice
		hasQuote := false
		if q, ok := m.quotes[h.Symbol]; ok && q.Price > 0 {
			price = q.Price
			hasQuote = true
		}

		value := h.Shares * price
		plPct := 0.0
		hasPL := false
		if hasQuote && h.AvgPrice > 0 {
			plPct = (price - h.AvgPrice) / h.AvgPrice * 100
			hasPL = true
		}

		currency := h.Currency
		if currency == "" {
			currency = detectCurrency(h.Symbol)
		}

		rows = append(rows, positionRow{
			symbol:   h.Symbol,
			shares:   h.Shares,
			price:    price,
			hasQuote: hasQuote,
			value:    value,
			plPct:    plPct,
			hasPL:    hasPL,
			currency: currency,
		})
		totalValue += value
	}

	for i := range rows {
		if totalValue > 0 {
			rows[i].weight = rows[i].value / totalValue * 100
		}
	}

	return rows, totalValue
}

func renderPortfolioHeader(totalValue float64, currency string) string {
	label := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("PORTFOLIO VALUE  ")
	value := lipgloss.NewStyle().Foreground(theme.ColorText).Bold(true).Render(formatMoney(totalValue, currency))
	return label + value
}

func (m Model) positionsTableView(rows []positionRow) string {
	if len(rows) == 0 {
		return ""
	}

	header := lipgloss.NewStyle().Foreground(theme.ColorMuted).
		Render(fmt.Sprintf("  %-8s %10s %12s %14s %8s %9s", "SYMBOL", "SHARES", "PRICE", "VALUE", "WEIGHT", "P/L"))

	lines := []string{header}
	for i, row := range rows {
		marker := "  "
		symStyle := lipgloss.NewStyle().Foreground(theme.ColorText)
		if i == m.selectedIdx {
			marker = "▸ "
			symStyle = symStyle.Foreground(theme.Current().Accent).Bold(true)
		}

		priceColor := theme.ColorText
		if !row.hasQuote {
			priceColor = theme.ColorMuted
		}
		sharesStr := lipgloss.NewStyle().Foreground(theme.ColorText).Render(fmt.Sprintf("%10.2f", row.shares))
		priceStr := lipgloss.NewStyle().Foreground(priceColor).Render(fmt.Sprintf("%12s", formatMoney(row.price, row.currency)))
		valueStr := lipgloss.NewStyle().Foreground(theme.ColorText).Render(fmt.Sprintf("%14s", formatMoney(row.value, row.currency)))
		weightStr := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(fmt.Sprintf("%7.1f%%", row.weight))

		var plStr string
		switch {
		case m.quotesLoading && !row.hasPL:
			plStr = lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(fmt.Sprintf("%9s", "…"))
		case !row.hasPL:
			plStr = lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(fmt.Sprintf("%9s", "—"))
		default:
			plStyle := theme.PositiveChange
			if row.plPct < 0 {
				plStyle = theme.NegativeChange
			}
			plStr = plStyle.Render(fmt.Sprintf("%+8.2f%%", row.plPct))
		}

		sym := symStyle.Render(fmt.Sprintf("%-8s", truncate(row.symbol, 8)))
		lines = append(lines, fmt.Sprintf("%s%s %s %s %s %s %s", marker, sym, sharesStr, priceStr, valueStr, weightStr, plStr))
	}
	return lipgloss.JoinVertical(lipgloss.Left, lines...)
}

func (m Model) View() string {
	switch m.mode {
	case modeAdd:
		return m.addFormView()
	case modeSell:
		return m.sellFormView()
	case modeChart:
		return m.chartOverlayView()
	case modeNewsDetail:
		return m.newsDetailView()
	case modeHelp:
		return m.helpView()
	default:
		return m.mainView()
	}
}

func (m Model) mainView() string {
	if m.LoadErr != nil {
		return m.loadErrorView(m.LoadErr)
	}

	if len(m.Holdings) == 0 {
		empty := lipgloss.JoinVertical(lipgloss.Center,
			lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("No holdings yet."),
			"",
			lipgloss.NewStyle().Foreground(theme.Current().Accent).Bold(true).Render("Press 'a' to add your first position"),
		)
		return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, empty,
			lipgloss.WithWhitespaceForeground(theme.ColorBg))
	}

	bodyH := max(m.Height-2, 10)
	rows, totalValue := m.computePositions()

	// The positions table needs roughly 68 content columns; below that a
	// side-by-side layout would squeeze both panes into an unreadable,
	// wrapping mess. Stack the insights window below the allocation pane
	// instead once the terminal gets too narrow for two comfortable columns.
	const minLeftW, minRightW = 70, 38

	var body string
	if m.Width >= minLeftW+minRightW+3 {
		leftW := clampInt(m.Width*3/5, minLeftW, m.Width-minRightW-3)
		rightW := m.Width - leftW - 3
		leftPane := m.leftPaneView(rows, totalValue, leftW-2, bodyH)
		rightPane := m.insightsView(rightW-2, bodyH)
		body = lipgloss.JoinHorizontal(lipgloss.Top, leftPane, " ", rightPane)
	} else {
		topH := clampInt(bodyH*3/5, 14, bodyH-8)
		botH := max(bodyH-topH-1, 8)
		leftPane := m.leftPaneView(rows, totalValue, m.Width-2, topH)
		rightPane := m.insightsView(m.Width-2, botH)
		body = lipgloss.JoinVertical(lipgloss.Left, leftPane, rightPane)
	}

	footer := lipgloss.NewStyle().Foreground(theme.ColorMuted).
		Render("  a add  d sell  ↵ chart  n news  ? help  r refresh  ↑↓ select  ← → news  Esc back")

	var alerts []string
	if m.SaveErr != nil {
		alerts = append(alerts, lipgloss.NewStyle().Foreground(theme.ColorRed).Bold(true).
			Render("⚠ Could not save "+data.PortfolioPath+": "+m.SaveErr.Error()))
	}
	if m.rateLimited {
		alerts = append(alerts, lipgloss.NewStyle().Foreground(theme.ColorWarning).Bold(true).
			Render(fmt.Sprintf("⚠ Yahoo Finance rate limit — quotes retry in %s", m.rateLimitRetry.Round(time.Second))))
	}
	if m.notice != "" {
		alerts = append(alerts, lipgloss.NewStyle().Foreground(theme.Current().Accent).Render(m.notice))
	}
	if len(alerts) > 0 {
		body = lipgloss.JoinVertical(lipgloss.Left, body, "", lipgloss.JoinVertical(lipgloss.Left, alerts...))
	}

	return lipgloss.JoinVertical(lipgloss.Left, body, footer)
}

// loadErrorView renders a failed portfolio load instead of silently showing
// an empty portfolio.
func (m Model) loadErrorView(err error) string {
	content := lipgloss.JoinVertical(lipgloss.Center,
		lipgloss.NewStyle().Foreground(theme.ColorRed).Bold(true).Render("Could not read "+data.PortfolioPath),
		"",
		lipgloss.NewStyle().Foreground(theme.ColorText).Render(err.Error()),
		"",
		lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("Fix the file and restart to manage your portfolio"),
	)
	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

func (m Model) leftPaneView(rows []positionRow, totalValue float64, width, height int) string {
	primaryCurrency := "USD"
	if len(rows) > 0 && rows[0].currency != "" {
		primaryCurrency = rows[0].currency
	}
	header := renderPortfolioHeader(totalValue, primaryCurrency)
	if m.quotesLoading {
		header += lipgloss.NewStyle().Foreground(theme.ColorMuted).Italic(true).Render("  refreshing…")
	}

	innerW := width - 4 // account for Padding(1, 2)
	allocH := clampInt(height*2/5, 8, 17)
	alloc := allocationView(m.Holdings, m.quotes, innerW, allocH)
	alloc = lipgloss.PlaceHorizontal(innerW, lipgloss.Center, alloc)

	table := m.positionsTableView(rows)

	content := lipgloss.JoinVertical(lipgloss.Left,
		header,
		"",
		alloc,
		"",
		sectionHeader("POSITIONS"),
		table,
	)

	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.ColorBorder).
		Padding(1, 2).
		Width(width).
		Height(height).
		Render(content)
}

func (m Model) addFormView() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current().Accent).
		Padding(1, 3).
		Render(m.form.View())

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

func (m Model) sellFormView() string {
	var sym, position string
	if m.selectedIdx >= 0 && m.selectedIdx < len(m.Holdings) {
		h := m.Holdings[m.selectedIdx]
		sym = h.Symbol
		cur := h.Currency
		if cur == "" {
			cur = detectCurrency(h.Symbol)
		}
		position = fmt.Sprintf("Current: %.2f shares @ avg %s", h.Shares, formatMoney(h.AvgPrice, cur))
	}

	labelStyle := lipgloss.NewStyle().Foreground(theme.ColorMuted).Width(11)
	row := func(label string, content string) string {
		return labelStyle.Render(label) + content
	}

	content := lipgloss.JoinVertical(lipgloss.Left,
		lipgloss.NewStyle().Foreground(theme.ColorRed).Bold(true).Render("Sell "+sym),
		"",
		lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(position),
		"",
		row("Shares", m.sellForm.input.View()),
	)

	if m.sellForm.errMsg != "" {
		content = lipgloss.JoinVertical(lipgloss.Left, content, "",
			lipgloss.NewStyle().Foreground(theme.ColorRed).Render(m.sellForm.errMsg))
	}

	help := lipgloss.NewStyle().Foreground(theme.ColorMuted).
		Render("Enter sell · blank = sell all · Esc cancel")
	content = lipgloss.JoinVertical(lipgloss.Left, content, "", help)

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.ColorRed).
		Padding(1, 3).
		Render(content)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

func (m Model) chartOverlayView() string {
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current().Accent).
		Render(m.Chart.View())

	hint := lipgloss.NewStyle().Foreground(theme.ColorMuted).
		Render("1/2/3/4 range  Tab chart type  Esc close")

	content := lipgloss.JoinVertical(lipgloss.Center, box, hint)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, content,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

func (m Model) newsDetailView() string {
	var body string
	switch {
	case m.tickerNewsLoading:
		body = lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("Loading news…")
	case m.tickerNewsErr != "":
		body = lipgloss.NewStyle().Foreground(theme.ColorRed).Render("Error: " + m.tickerNewsErr)
	case len(m.tickerNews) == 0:
		body = lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("No news found.")
	default:
		item := m.tickerNews[m.tickerNewsScroll]
		sym := m.Holdings[m.selectedIdx].Symbol

		title := lipgloss.NewStyle().Foreground(theme.Current().Accent).Bold(true).Render("— " + sym + " News —")
		divider := lipgloss.NewStyle().Foreground(theme.ColorBorder).Render(strings.Repeat("─", 50))

		headline := lipgloss.NewStyle().Foreground(theme.ColorText).Bold(true).Render(item.Headline)
		meta := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(item.Source + " · " + timeAgo(item.Datetime))

		summary := lipgloss.NewStyle().Foreground(theme.ColorText).
			Width(48).Render(truncate(item.Summary, 300))

		nav := ""
		if len(m.tickerNews) > 1 {
			nav = lipgloss.NewStyle().Foreground(theme.ColorMuted).Render(
				fmt.Sprintf("← → navigate  (%d/%d)  ", m.tickerNewsScroll+1, len(m.tickerNews)))
		}
		hint := lipgloss.NewStyle().Foreground(theme.ColorMuted).Render("Esc / n close")

		body = lipgloss.JoinVertical(lipgloss.Left,
			title,
			divider,
			"",
			headline,
			meta,
			"",
			summary,
			"",
			nav+hint,
		)
	}

	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(theme.Current().Accent).
		Padding(2, 3).
		Render(body)

	return lipgloss.Place(m.Width, m.Height, lipgloss.Center, lipgloss.Center, box,
		lipgloss.WithWhitespaceForeground(theme.ColorBg))
}

func currencySymbol(currency string) string {
	switch currency {
	case "USD":
		return "$"
	case "CAD":
		return "C$"
	case "INR":
		return "₹"
	case "GBP":
		return "£"
	case "EUR":
		return "€"
	case "JPY":
		return "¥"
	case "CNY":
		return "CN¥"
	case "AUD":
		return "A$"
	case "CHF":
		return "CHF"
	case "NZD":
		return "NZ$"
	case "KRW":
		return "₩"
	case "BRL":
		return "R$"
	default:
		return ""
	}
}

// formatMoney renders an amount with thousands separators and its currency
// symbol, e.g. "$12,345.67", "₹1,204.10", or "-C$500.00". When currency is
// empty no symbol is prefixed.
func formatMoney(v float64, currency string) string {
	symbol := currencySymbol(currency)
	neg := v < 0
	if neg {
		v = -v
	}
	whole := int64(v)
	frac := int(math.Round((v - float64(whole)) * 100))
	if frac == 100 {
		whole++
		frac = 0
	}

	ws := strconv.FormatInt(whole, 10)
	var grouped strings.Builder
	for i, d := range ws {
		if i > 0 && (len(ws)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(d)
	}

	sign := ""
	if neg {
		sign = "-"
	}
	return fmt.Sprintf("%s%s%s.%02d", sign, symbol, grouped.String(), frac)
}
