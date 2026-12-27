package usage

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app"
	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/kit"
	"ccswitch-mobile/internal/view/theme"
)

// Page renders Tab 2: Usage Statistics with interactive trend chart and breakdowns.
type Page struct {
	api         app.API
	rng         model.UsageRangePreset
	appType     string // "all" or specific appType
	metric      string // "tokens" | "cost" | "requests"
	tab         string // "providers" | "models" | "logs"
	selectedIdx int
	widgetOpen  bool
	widgetKind  string // "compact" | "wide"
	onGoDevices func()
	onToast     func(string, bool)
}

func New(api app.API, onGoDevices func(), onToast func(string, bool)) *Page {
	return &Page{
		api:         api,
		rng:         model.Range7d,
		appType:     "all",
		metric:      "tokens",
		tab:         "providers",
		selectedIdx: -1,
		widgetKind:  "compact",
		onGoDevices: onGoDevices,
		onToast:     onToast,
	}
}

func (p *Page) Reload(run kit.Runner) {
	rng := p.rng
	at := p.appType
	run(func() error {
		return p.api.LoadUsage(context.Background(), rng, at)
	}, nil)
}

func (p *Page) View(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	conn := p.api.Connection()
	if conn.Status == "disconnected" {
		kit.Card(c).AlignItems(ui.Center).Padding(32, 20).Gap(12).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("尚未配对桌面端"))
			kit.PrimaryButton(c, i18n.T("探测局域网设备"), p.onGoDevices)
		})
		return
	}

	// Range selector
	kit.Segmented(c, string(p.rng), []kit.SegmentOption{
		{Value: string(model.RangeToday), Label: i18n.T("今日")},
		{Value: string(model.Range24h), Label: i18n.T("24h")},
		{Value: string(model.Range7d), Label: i18n.T("7天")},
		{Value: string(model.Range14d), Label: i18n.T("14天")},
		{Value: string(model.Range30d), Label: i18n.T("30天")},
	}, func(v string) {
		p.rng = model.UsageRangePreset(v)
		p.selectedIdx = -1
		p.Reload(run)
	})

	// Only use the unfiltered overview for navigation, never for metrics.
	apps := p.api.UsageOverview(p.rng, "all")
	if apps == nil && p.appType != "all" {
		apps = p.api.UsageOverview(p.rng, p.appType)
	}
	if p.appType != "all" || (apps != nil && len(apps.ByApp) > 0) {
		ui.Row(c).Gap(6).Wrap().Children(func() {
			p.appChip(c, "all", i18n.T("全部"), run)
			found := false
			if apps != nil {
				for _, a := range apps.ByApp {
					p.appChip(c, a.AppType, displayApp(a.AppType), run)
					found = found || a.AppType == p.appType
				}
			}
			if !found && p.appType != "all" {
				p.appChip(c, p.appType, displayApp(p.appType), run)
			}
		})
	}
	ov := p.api.UsageOverview(p.rng, p.appType)
	if ov == nil {
		kit.Card(c).AlignItems(ui.Center).Padding(28, 20).Gap(8).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("暂无用量数据"))
			theme.Text(c, theme.TextCaption, i18n.T("当前筛选条件下尚未获取到用量数据。")).
				TextColor(k.Muted).TextAlign(ui.Center)
			kit.SecondaryButton(c, i18n.T("刷新"), "refresh", func() { p.Reload(run) })
		})
		p.widgetEntryCard(c)
		return
	}

	// 2x2 Hero Metric Cards (clickable to switch chart metric)
	costVal, _ := strconv.ParseFloat(ov.Summary.TotalCost, 64)
	ui.Grid(c).ColumnTracks(ui.Fr(1), ui.Fr(1)).GapX(theme.CardGap).GapY(theme.CardGap).Children(func() {
		p.metricCard(c, "tokens", i18n.T("总 Token"),
			theme.FmtCompactTokens(ov.Summary.RealTotalTokens),
			fmt.Sprintf("In %s · Out %s", theme.FmtCompactTokens(ov.Summary.TotalInputTokens), theme.FmtCompactTokens(ov.Summary.TotalOutputTokens)))
		p.metricCard(c, "cost", i18n.T("预估费用"),
			theme.FmtCost(costVal, ov.Currency, ov.ExchangeRates),
			i18n.Tf("成功率 %.1f%%", ov.Summary.SuccessRate))
		p.metricCard(c, "requests", i18n.T("请求次数"),
			fmt.Sprintf("%d", ov.Summary.TotalRequests),
			displayApp(p.appType))
		p.metricCard(c, "tokens", i18n.T("缓存命中"),
			fmt.Sprintf("%.1f%%", ov.Summary.CacheHitRate*100),
			fmt.Sprintf("Read %s", theme.FmtCompactTokens(ov.Summary.TotalCacheReadTokens)))
	})

	// Trend Chart Card
	p.trendCard(c, ov)

	// Breakdown Tabs
	kit.Segmented(c, p.tab, []kit.SegmentOption{
		{Value: "providers", Label: i18n.T("供应商")},
		{Value: "models", Label: i18n.T("模型")},
		{Value: "logs", Label: i18n.T("最近请求")},
	}, func(v string) {
		p.tab = v
	})

	switch p.tab {
	case "providers":
		p.providersCard(c, ov)
	case "models":
		p.modelsCard(c, ov)
	case "logs":
		p.logsCard(c, ov)
	}

	p.widgetEntryCard(c)
}

func (p *Page) appChip(c *ui.Context, id, label string, run kit.Runner) {
	k := theme.Tokens(c)
	active := p.appType == id
	bg, fg := k.Card, k.Muted
	if active {
		bg, fg = k.Accent, k.OnAccent
	}
	btn := ui.ButtonBase(c.Key("app:"+id)).
		Height(32).
		Padding(0, 12).
		Radius(theme.RadiusFull).
		Background(bg).
		Center().
		Cursor(ui.CursorPointer).
		Label(label)
	if !active {
		theme.Elevate(c, btn, theme.ElevButton)
	}
	btn.Children(func() {
		theme.Text(c, theme.TextCaption, label).TextColor(fg).FontWeight(500).SingleLine()
	})
	if btn.Clicked() {
		p.appType = id
		p.selectedIdx = -1
		p.Reload(run)
	}
}

func (p *Page) metricCard(c *ui.Context, metric, label, value, sub string) {
	k := theme.Tokens(c)
	active := p.metric == metric && label != i18n.T("缓存命中")
	card := ui.ButtonBase(c.Key("mc:" + label)).
		Column().
		AlignItems(ui.Start).
		Gap(4).
		Padding(14).
		Radius(theme.RadiusCard).
		Background(k.Card).
		Cursor(ui.CursorPointer).
		Label(label + " " + value)
	theme.Elevate(c, card, theme.ElevCard)
	if active {
		card.Border(1.5, k.Accent)
	}
	card.Children(func() {
		theme.Text(c, theme.TextCaption, label).TextColor(k.Muted).SingleLine()
		theme.Num(c, theme.TextHeroNum, value).TextColor(k.Text).SingleLine()
		theme.Num(c, theme.TextMini, sub).TextColor(k.Muted).SingleLine()
	})
	if card.Clicked() {
		p.metric = metric
	}
}

func (p *Page) trendCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(10).Children(func() {
		metricTitle := i18n.T("总 Token")
		barColor := k.Accent
		switch p.metric {
		case "cost":
			metricTitle = i18n.T("预估费用")
			barColor = k.ChartAlt
		case "requests":
			metricTitle = i18n.T("请求次数")
			barColor = k.ChartCache
		}

		detail := ""
		if p.selectedIdx >= 0 && p.selectedIdx < len(ov.Trends) {
			pt := ov.Trends[p.selectedIdx]
			cost, _ := strconv.ParseFloat(pt.TotalCost, 64)
			switch p.metric {
			case "cost":
				detail = fmt.Sprintf("%s · %s", shortDate(pt.Date), theme.FmtCost(cost, ov.Currency, ov.ExchangeRates))
			case "requests":
				detail = fmt.Sprintf("%s · %d", shortDate(pt.Date), pt.RequestCount)
			default:
				detail = fmt.Sprintf("%s · %s", shortDate(pt.Date), theme.FmtCompactTokens(pt.TotalTokens))
			}
		}

		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			theme.Text(c, theme.TextSection, metricTitle+" · "+i18n.T("趋势"))
			if detail != "" {
				theme.Num(c, theme.TextCaption, detail).TextColor(k.AccentText).FontWeight(600)
			}
		})

		if len(ov.Trends) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}

		vals := make([]float64, len(ov.Trends))
		maxVal := 0.0
		for i, pt := range ov.Trends {
			var v float64
			switch p.metric {
			case "cost":
				v, _ = strconv.ParseFloat(pt.TotalCost, 64)
			case "requests":
				v = float64(pt.RequestCount)
			default:
				v = float64(pt.TotalTokens)
			}
			vals[i] = v
			if v > maxVal {
				maxVal = v
			}
		}
		if maxVal <= 0 {
			maxVal = 1
		}

		chart := ui.Box(c).Draw(func(pt *ui.Painter, r ui.Rect) {
			n := len(vals)
			if n == 0 || r.W <= 0 || r.H <= 0 {
				return
			}
			slotW := r.W / float32(n)
			barW := slotW * 0.62
			if barW > 24 {
				barW = 24
			}
			if barW < 4 {
				barW = 4
			}
			plotH := r.H - 18
			// Subtle baseline
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + plotH, W: r.W, H: 1}, k.Hair, 0)
			for i, v := range vals {
				bh := float32((v / maxVal) * float64(plotH-6))
				if v > 0 && bh < 4 {
					bh = 4
				}
				x := r.X + float32(i)*slotW + (slotW-barW)/2
				y := r.Y + plotH - bh
				col := barColor
				if p.selectedIdx >= 0 && p.selectedIdx != i {
					col = k.Track
				}
				pt.Fill(ui.Rect{X: x, Y: y, W: barW, H: bh}, col, barW/3)
			}
		}).Height(136).Cursor(ui.CursorPointer)
		if chart.Clicked() {
			if len(ov.Trends) > 0 {
				if p.selectedIdx < len(ov.Trends)-1 {
					p.selectedIdx++
				} else {
					p.selectedIdx = -1
				}
			}
		}

		// Date ticks (first / middle / last)
		ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
			theme.Num(c, theme.TextMini, shortDate(ov.Trends[0].Date)).TextColor(k.Muted)
			if len(ov.Trends) > 2 {
				theme.Num(c, theme.TextMini, shortDate(ov.Trends[len(ov.Trends)/2].Date)).TextColor(k.Muted)
			}
			if len(ov.Trends) > 1 {
				theme.Num(c, theme.TextMini, shortDate(ov.Trends[len(ov.Trends)-1].Date)).TextColor(k.Muted)
			}
		})
	})
}

func (p *Page) providersCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(10).Children(func() {
		if len(ov.Providers) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		var maxTok uint64 = 1
		for _, r := range ov.Providers {
			if r.TotalTokens > maxTok {
				maxTok = r.TotalTokens
			}
		}
		for i, r := range ov.Providers {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			cost, _ := strconv.ParseFloat(r.TotalCost, 64)
			frac := float32(float64(r.TotalTokens) / float64(maxTok))
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					theme.Text(c, theme.TextBodyStrong, r.ProviderName).SingleLine().Shrink(1).MinWidth(0)
					theme.Num(c, theme.TextBodyStrong, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).SingleLine().Shrink(0)
				})
				ui.Box(c).Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, k.Track, r.H/2)
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, k.Accent, r.H/2)
				}).Height(6)
				ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
					theme.Num(c, theme.TextMini, fmt.Sprintf("%s · %d req", displayApp(r.AppType), r.RequestCount)).TextColor(k.Muted)
					theme.Num(c, theme.TextMini, theme.FmtCompactTokens(r.TotalTokens)+" tok").TextColor(k.Muted)
				})
			})
		}
	})
}

func (p *Page) modelsCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(10).Children(func() {
		if len(ov.Models) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		var maxTok uint64 = 1
		for _, r := range ov.Models {
			if r.TotalTokens > maxTok {
				maxTok = r.TotalTokens
			}
		}
		for i, r := range ov.Models {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			cost, _ := strconv.ParseFloat(r.TotalCost, 64)
			frac := float32(float64(r.TotalTokens) / float64(maxTok))
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					theme.Text(c, theme.TextBodyStrong, r.Model).SingleLine().Shrink(1).MinWidth(0)
					theme.Num(c, theme.TextBodyStrong, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).SingleLine().Shrink(0)
				})
				ui.Box(c).Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}, k.Track, r.H/2)
					pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * frac, H: r.H}, k.ChartAlt, r.H/2)
				}).Height(6)
				ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
					theme.Num(c, theme.TextMini, fmt.Sprintf("%d req · %.1f%% ok", r.RequestCount, r.SuccessRate)).TextColor(k.Muted)
					theme.Num(c, theme.TextMini, theme.FmtCompactTokens(r.TotalTokens)+" tok").TextColor(k.Muted)
				})
			})
		}
	})
}

func (p *Page) logsCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(10).Children(func() {
		if len(ov.RecentLogs) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		for i, log := range ov.RecentLogs {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			tone := kit.BadgeOk
			if log.StatusCode >= 400 || log.StatusCode == 0 {
				tone = kit.BadgeBad
			}
			cost, _ := strconv.ParseFloat(log.TotalCostUSD, 64)
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
						kit.Badge(c, fmt.Sprintf("%d", log.StatusCode), tone)
						theme.Text(c, theme.TextBodyStrong, log.Model).SingleLine().Shrink(1).MinWidth(0)
					})
					theme.Num(c, theme.TextCaption, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).SingleLine().Shrink(0)
				})
				meta := fmt.Sprintf("%s · %.1fs · In %s · Out %s",
					log.ProviderName,
					float64(log.LatencyMs)/1000.0,
					theme.FmtCompactTokens(uint64(log.InputTokens)),
					theme.FmtCompactTokens(uint64(log.OutputTokens)),
				)
				theme.Num(c, theme.TextMini, meta).TextColor(k.Muted).SingleLine()
				if log.ErrorMessage != "" {
					theme.Text(c, theme.TextMini, log.ErrorMessage).TextColor(k.BadText).SingleLine()
				}
			})
		}
	})
}

func shortDate(s string) string {
	if len(s) >= 10 {
		return s[5:10]
	}
	return s
}

func displayApp(a string) string {
	switch strings.ToLower(a) {
	case "", "all":
		return i18n.T("全部")
	case "claude":
		return "Claude"
	case "codex":
		return "Codex"
	case "agy":
		return "Antigravity"
	case "gemini":
		return "Gemini"
	case "claude-desktop":
		return "Claude Desk"
	default:
		return a
	}
}
