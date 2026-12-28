package usage

import (
	"context"
	"fmt"
	"strconv"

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
	appScroll   ui.ScrollState
	revealApp   string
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

func (p *Page) SetBreakdownTab(tab string) {
	switch tab {
	case "providers", "models", "logs":
		p.tab = tab
	}
}

func (p *Page) CurrentFilter() (model.UsageRangePreset, string) {
	return p.rng, p.appType
}

func (p *Page) AppScrollX() (x, maxX float32) {
	return p.appScroll.X, p.appScroll.MaxX
}

func (p *Page) Reload(run kit.Runner) {
	rng := p.rng
	at := p.appType
	needAll := at != "all" && p.api.UsageOverview(rng, "all") == nil
	run(func() error {
		if needAll {
			_ = p.api.LoadUsage(context.Background(), rng, "all")
		}
		return p.api.LoadUsage(context.Background(), rng, at)
	}, nil)
}

func (p *Page) View(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	conn := p.api.Connection()
	if conn.Status == "disconnected" {
		kit.Card(c).AlignItems(ui.Center).Padding(36, 22).Gap(12).Children(func() {
			ui.Box(c).Size(68, 68).Radius(theme.RadiusFull).Background(k.AccentSoft).Center().Children(func() {
				kit.IconBox(c, "chart", 48, 24, theme.RadiusFull, k.Card, k.AccentText).Border(1, k.CardBorder)
			})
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
		{Value: string(model.RangeAll), Label: i18n.T("全部")},
	}, func(v string) {
		p.rng = model.UsageRangePreset(v)
		p.selectedIdx = -1
		p.Reload(run)
	})

	// Only use the unfiltered overview for navigation, never for metrics.
	apps := p.api.UsageOverview(p.rng, "all")
	ov := p.api.UsageOverview(p.rng, p.appType)
	appList := collectUsageApps(apps, ov, p.appType)
	if ov != nil || apps != nil || len(appList) > 0 {
		rail := ui.ScrollHorizontal(c.Key("app:rail")).
			TrackScroll(&p.appScroll).
			Shrink(0).
			AlignItems(ui.Center).
			Gap(7).
			Padding(2, 2).
			Scrollbars(false)
		rail.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputScroll && ev.DX == 0 && ev.DY != 0 && !ev.Precise && p.appScroll.MaxX > 0 {
				next := p.appScroll.X + ev.DY
				if next < 0 {
					next = 0
				}
				if next > p.appScroll.MaxX {
					next = p.appScroll.MaxX
				}
				if next != p.appScroll.X {
					p.appScroll.X = next
					return true
				}
			}
			return false
		})
		rail.Children(func() {
			p.appChip(c, "all", i18n.T("全部"), run)
			for _, appID := range appList {
				p.appChip(c, appID, displayApp(appID), run)
			}
		})
	}
	if ov == nil {
		kit.Card(c).AlignItems(ui.Center).Padding(30, 20).Gap(10).Children(func() {
			theme.Text(c, theme.TextSection, i18n.T("暂无用量数据"))
			theme.Text(c, theme.TextCaption, i18n.T("当前筛选条件下尚未获取到用量数据。")).
				TextColor(k.Muted).TextAlign(ui.Center)
			kit.SecondaryButton(c, i18n.T("刷新"), "refresh", func() { p.Reload(run) })
		})
		p.widgetEntryCard(c)
		return
	}

	// 2x2 Hero Metric Cards (first 3 switch the chart metric; cache hit is informational)
	costVal, _ := strconv.ParseFloat(ov.Summary.TotalCost, 64)
	ui.Grid(c).ColumnTracks(ui.Fr(1), ui.Fr(1)).GapX(theme.CardGap).GapY(theme.CardGap).Children(func() {
		p.metricCard(c, "tokens", true, "spark", k.Accent, k.AccentSoft, k.AccentText,
			i18n.T("总 Token"),
			theme.FmtCompactTokens(ov.Summary.RealTotalTokens),
			fmt.Sprintf("In %s · Out %s", theme.FmtCompactTokens(ov.Summary.TotalInputTokens), theme.FmtCompactTokens(ov.Summary.TotalOutputTokens)),
			"")
		p.metricCard(c, "cost", true, "wallet", k.ChartAlt, k.ChartAltSoft, k.ChartAltText,
			i18n.T("预估费用"),
			theme.FmtCost(costVal, ov.Currency, ov.ExchangeRates),
			i18n.Tf("成功率 %.1f%%", ov.Summary.SuccessRate),
			"")
		p.metricCard(c, "requests", true, "bolt", k.ChartCache, k.ChartCacheSoft, k.ChartCacheText,
			i18n.T("请求次数"),
			fmt.Sprintf("%d", ov.Summary.TotalRequests),
			displayApp(p.appType),
			p.appType)
		p.metricCard(c, "cache", false, "layers", k.Ok, k.OkSoft, k.OkText,
			i18n.T("缓存命中"),
			fmt.Sprintf("%.1f%%", ov.Summary.CacheHitRate*100),
			fmt.Sprintf("Read %s", theme.FmtCompactTokens(ov.Summary.TotalCacheReadTokens)),
			"")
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

	ui.Column(c.Key("bd:" + p.tab)).Transition(theme.SubTabTransition()).Children(func() {
		switch p.tab {
		case "providers":
			p.providersCard(c, ov)
		case "models":
			p.modelsCard(c, ov)
		case "logs":
			p.logsCard(c, ov)
		}
	})

	p.widgetEntryCard(c)
}

func (p *Page) appChip(c *ui.Context, id, label string, run kit.Runner) {
	k := theme.Tokens(c)
	active := p.appType == id
	fg := k.Text
	weight := 500
	if active {
		fg = k.AccentText
		weight = 600
	}
	btn := ui.ButtonBase(c.Key("app:"+id)).
		Height(34).
		Padding(0, 12, 0, 9).
		Radius(theme.RadiusFull).
		Row().
		AlignItems(ui.Center).
		Justify(ui.Center).
		Gap(6).
		Shrink(0).
		Cursor(ui.CursorPointer).
		Label(label)
	if active {
		btn.Background(k.AccentSoft).Border(1.5, k.Accent)
	} else {
		btn.Background(k.Card).Border(1, k.CardBorder)
	}
	theme.PressScale(btn, btn.Pressed(), 0.95)
	btn.Children(func() {
		ui.Box(c).TextColor(fg).Center().Shrink(0).Children(func() {
			kit.AppGlyph(c, id, 15)
		})
		theme.Text(c, theme.TextCaption, label).TextColor(fg).FontWeight(weight).SingleLine()
	})
	if btn.Clicked() {
		p.appType = id
		p.selectedIdx = -1
		p.revealApp = id
		p.Reload(run)
	}
	if p.revealApp == id {
		btn.ScrollIntoView(ui.ScrollIntoViewOptions{
			Inline:    ui.ScrollCenter,
			Block:     ui.ScrollNearest,
			Animation: &theme.SpringSnappy,
		})
		p.revealApp = ""
	}
}

func (p *Page) metricCard(c *ui.Context, metric string, selectable bool, icon string, accent, soft, softText ui.Color, label, value, sub, subApp string) {
	k := theme.Tokens(c)
	active := selectable && p.metric == metric
	card := ui.ButtonBase(c.Key("mc:"+metric)).
		Column().
		AlignItems(ui.Stretch).
		Gap(6).
		Padding(14).
		Radius(theme.RadiusCard).
		Background(k.Card).
		Label(label + " " + value)
	if selectable {
		card.Cursor(ui.CursorPointer)
	}
	theme.Elevate(c, card, theme.ElevCard)
	if active {
		card.Border(1.5, accent)
	}
	if selectable {
		theme.PressScale(card, card.Pressed(), 0.97)
	}
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			theme.Text(c, theme.TextCaption, label).TextColor(k.Muted).SingleLine().Shrink(1).MinWidth(0)
			kit.IconBox(c, icon, 26, 14, theme.RadiusSm, soft, softText)
		})
		theme.Num(c, theme.TextHeroNum, value).
			TextColor(k.Text).
			SingleLine().
			ContentTransition(theme.NumericRoll)
		if subApp != "" && subApp != "all" {
			ui.Row(c).AlignItems(ui.Center).Gap(5).MinWidth(0).Children(func() {
				kit.AppGlyph(c, subApp, 13)
				theme.Num(c, theme.TextMini, sub).TextColor(k.Muted).SingleLine()
			})
		} else {
			theme.Num(c, theme.TextMini, sub).TextColor(k.Muted).SingleLine()
		}
	})
	if selectable && card.Clicked() {
		p.metric = metric
	}
}

func (p *Page) trendCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(10).Children(func() {
		metricTitle := i18n.T("总 Token")
		barStart, barEnd := k.Accent, k.AccentEnd
		badgeTone := kit.BadgeAccent
		switch p.metric {
		case "cost":
			metricTitle = i18n.T("预估费用")
			barStart, barEnd = k.ChartAlt, k.ChartAltEnd
			badgeTone = kit.BadgeTeal
		case "requests":
			metricTitle = i18n.T("请求次数")
			barStart, barEnd = k.ChartCache, k.ChartCacheEnd
			badgeTone = kit.BadgeIndigo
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

		maxText := ""
		if maxVal > 0 {
			switch p.metric {
			case "cost":
				maxText = "Max " + theme.FmtCost(maxVal, ov.Currency, ov.ExchangeRates)
			case "requests":
				maxText = fmt.Sprintf("Max %.0f", maxVal)
			default:
				maxText = "Max " + theme.FmtCompactTokens(uint64(maxVal))
			}
		}

		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
				ui.Box(c).Size(8, 8).Radius(theme.RadiusFull).Background(barStart).Shrink(0)
				theme.Text(c, theme.TextSection, metricTitle+" · "+i18n.T("趋势"))
			})
			if detail != "" {
				kit.Badge(c, detail, badgeTone)
			} else if maxText != "" {
				kit.Badge(c, maxText, kit.BadgeNeutral)
			}
		})

		if len(ov.Trends) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		if maxVal <= 0 {
			maxVal = 1
		}

		chart := ui.Box(c.Key("trend:canvas")).Height(148).Cursor(ui.CursorPointer)
		animFracs := make([]float32, len(vals))
		for i, v := range vals {
			norm := float32(v / maxVal)
			anim := chart.AnimateTo(fmt.Sprintf("bar:%d", i), norm, theme.SpringSmooth)
			if anim < 0 {
				anim = 0
			}
			if anim > 1 {
				anim = 1
			}
			animFracs[i] = anim
		}

		chart.Draw(func(pt *ui.Painter, r ui.Rect) {
			n := len(vals)
			if n == 0 || r.W <= 0 || r.H <= 0 {
				return
			}
			topPad := float32(12)
			plotH := r.H - topPad - 4
			baseY := r.Y + topPad + plotH
			// Three subtle horizontal reference grid lines (top / mid / base)
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + topPad, W: r.W, H: 1}, k.GridLine, 0)
			pt.Fill(ui.Rect{X: r.X, Y: r.Y + topPad + plotH/2, W: r.W, H: 1}, k.GridLine, 0)
			pt.Fill(ui.Rect{X: r.X, Y: baseY, W: r.W, H: 1}, k.Hair, 0)

			slotW := r.W / float32(n)
			barW := slotW * 0.56
			if barW > 26 {
				barW = 26
			}
			if barW < 4 {
				barW = 4
			}
			if maxBar := slotW * 0.78; barW > maxBar {
				if maxBar < 1.5 {
					barW = 1.5
				} else {
					barW = maxBar
				}
			}
			for i, v := range vals {
				bh := animFracs[i] * plotH
				if v > 0 && bh < 4 {
					bh = 4
				}
				x := r.X + float32(i)*slotW + (slotW-barW)/2
				y := baseY - bh
				cr := barW / 3
				if p.selectedIdx >= 0 && p.selectedIdx != i {
					pt.Fill(ui.Rect{X: x, Y: y, W: barW, H: bh}, k.Track, cr)
				} else {
					pt.FillGradient(ui.Rect{X: x, Y: y, W: barW, H: bh}, theme.LinearGrad(barStart, barEnd, 180), cr)
					if p.selectedIdx == i {
						pt.Fill(ui.Rect{X: x + barW/2 - 2.5, Y: y - 8, W: 5, H: 5}, barStart, 2.5)
					}
				}
			}
		})
		if chart.Clicked() {
			if len(ov.Trends) > 0 {
				if p.selectedIdx < len(ov.Trends)-1 {
					p.selectedIdx++
				} else {
					p.selectedIdx = -1
				}
			}
		}

		// Date ticks aligned under bars
		if len(ov.Trends) <= 7 {
			ui.Row(c).Children(func() {
				for _, pt := range ov.Trends {
					theme.Num(c, theme.TextMini, shortDate(pt.Date)).
						TextColor(k.Muted).
						Grow(1).
						Basis(0).
						TextAlign(ui.Center).
						SingleLine()
				}
			})
		} else {
			idxs := []int{0, len(ov.Trends) / 3, (len(ov.Trends) * 2) / 3, len(ov.Trends) - 1}
			ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
				for _, idx := range idxs {
					theme.Num(c, theme.TextMini, shortDate(ov.Trends[idx].Date)).TextColor(k.Muted).SingleLine()
				}
			})
		}
	})
}

func (p *Page) providersCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(12).Children(func() {
		if len(ov.Providers) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		var maxTok uint64 = 1
		var totalTok uint64
		for _, r := range ov.Providers {
			if r.TotalTokens > maxTok {
				maxTok = r.TotalTokens
			}
			totalTok += r.TotalTokens
		}
		if totalTok == 0 {
			totalTok = 1
		}
		for i, r := range ov.Providers {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			cost, _ := strconv.ParseFloat(r.TotalCost, 64)
			frac := float32(float64(r.TotalTokens) / float64(maxTok))
			share := float64(r.TotalTokens) * 100 / float64(totalTok)
			barStart, barEnd := k.Accent, k.AccentEnd
			tone := kit.BadgeAccent
			if i%3 == 1 {
				barStart, barEnd = k.ChartAlt, k.ChartAltEnd
				tone = kit.BadgeTeal
			} else if i%3 == 2 {
				barStart, barEnd = k.ChartCache, k.ChartCacheEnd
				tone = kit.BadgeIndigo
			}
			ui.Column(c.Key("prov:" + r.ProviderID + ":" + r.AppType)).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(1).MinWidth(0).Children(func() {
						kit.BrandIconBox(c, kit.ResolveProviderIcon(r.ProviderName, r.AppType), r.ProviderName, 28, theme.RadiusSm)
						theme.Text(c, theme.TextBodyStrong, r.ProviderName).SingleLine().Shrink(1).MinWidth(0)
					})
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
						theme.Num(c, theme.TextBodyStrong, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).SingleLine()
						kit.Badge(c, fmt.Sprintf("%.0f%%", share), tone)
					})
				})
				bar := ui.Box(c.Key("pbar:" + r.ProviderID)).Height(6.5)
				anim := bar.AnimateTo("fill", frac, theme.SpringSmooth)
				bar.Draw(func(pt *ui.Painter, rect ui.Rect) {
					pt.Fill(rect, k.Track, rect.H/2)
					fw := rect.W * anim
					if fw > 0 {
						if fw < rect.H {
							fw = rect.H
						}
						if fw > rect.W {
							fw = rect.W
						}
						pt.FillGradient(ui.Rect{X: rect.X, Y: rect.Y, W: fw, H: rect.H}, theme.LinearGrad(barStart, barEnd, 90), rect.H/2)
					}
				})
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
						kit.AppGlyph(c, r.AppType, 13)
						theme.Num(c, theme.TextMini, fmt.Sprintf("%s · %d req", displayApp(r.AppType), r.RequestCount)).TextColor(k.Muted)
					})
					theme.Num(c, theme.TextMini, theme.FmtCompactTokens(r.TotalTokens)+" tok").TextColor(k.Muted)
				})
			})
		}
	})
}

func (p *Page) modelsCard(c *ui.Context, ov *model.UsageOverview) {
	k := theme.Tokens(c)
	kit.Card(c).Gap(12).Children(func() {
		if len(ov.Models) == 0 {
			theme.Text(c, theme.TextCaption, i18n.T("暂无用量数据")).TextColor(k.Muted)
			return
		}
		var maxTok uint64 = 1
		var totalTok uint64
		for _, r := range ov.Models {
			if r.TotalTokens > maxTok {
				maxTok = r.TotalTokens
			}
			totalTok += r.TotalTokens
		}
		if totalTok == 0 {
			totalTok = 1
		}
		for i, r := range ov.Models {
			if i > 0 {
				ui.Box(c).Height(1).Background(k.Hair)
			}
			cost, _ := strconv.ParseFloat(r.TotalCost, 64)
			frac := float32(float64(r.TotalTokens) / float64(maxTok))
			share := float64(r.TotalTokens) * 100 / float64(totalTok)
			ui.Column(c.Key("mod:" + r.Model)).Gap(6).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(1).MinWidth(0).Children(func() {
						kit.BrandIconBox(c, kit.ResolveModelIcon(r.Model), r.Model, 26, theme.RadiusSm)
						theme.Text(c, theme.TextBodyStrong, r.Model).SingleLine().Shrink(1).MinWidth(0)
					})
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
						theme.Num(c, theme.TextBodyStrong, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).SingleLine()
						kit.Badge(c, fmt.Sprintf("%.0f%%", share), kit.BadgeTeal)
					})
				})
				bar := ui.Box(c.Key("mbar:" + r.Model)).Height(6.5)
				anim := bar.AnimateTo("fill", frac, theme.SpringSmooth)
				bar.Draw(func(pt *ui.Painter, rect ui.Rect) {
					pt.Fill(rect, k.Track, rect.H/2)
					fw := rect.W * anim
					if fw > 0 {
						if fw < rect.H {
							fw = rect.H
						}
						if fw > rect.W {
							fw = rect.W
						}
						pt.FillGradient(ui.Rect{X: rect.X, Y: rect.Y, W: fw, H: rect.H}, theme.LinearGrad(k.ChartAlt, k.ChartAltEnd, 90), rect.H/2)
					}
				})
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
			ui.Column(c).Gap(5).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
						kit.AppGlyph(c, log.AppType, 16)
						kit.Badge(c, fmt.Sprintf("%d", log.StatusCode), tone)
						theme.Text(c, theme.TextBodyStrong, log.Model).SingleLine().Shrink(1).MinWidth(0)
					})
					theme.Num(c, theme.TextCaption, theme.FmtCost(cost, ov.Currency, ov.ExchangeRates)).FontWeight(600).SingleLine().Shrink(0)
				})
				meta := fmt.Sprintf("%s · %s · %.1fs · In %s · Out %s",
					displayApp(log.AppType),
					log.ProviderName,
					float64(log.LatencyMs)/1000.0,
					theme.FmtCompactTokens(uint64(log.InputTokens)),
					theme.FmtCompactTokens(uint64(log.OutputTokens)),
				)
				theme.Num(c, theme.TextMini, meta).TextColor(k.Muted).SingleLine()
				if log.ErrorMessage != "" {
					ui.Box(c).Background(k.BadSoft).Radius(theme.RadiusSm).Padding(5, 8).Children(func() {
						theme.Text(c, theme.TextMini, log.ErrorMessage).TextColor(k.BadText).SingleLine()
					})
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
	return kit.DisplayAppName(a)
}

func collectUsageApps(primary, fallback *model.UsageOverview, activeApp string) []string {
	seen := map[string]bool{"": true, "all": true}
	var out []string
	add := func(id string) {
		if seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}
	if primary != nil {
		for _, id := range primary.VisibleApps {
			add(id)
		}
	} else if fallback != nil {
		for _, id := range fallback.VisibleApps {
			add(id)
		}
	}
	if primary != nil {
		for _, a := range primary.ByApp {
			add(a.AppType)
		}
	}
	if fallback != nil {
		for _, a := range fallback.ByApp {
			add(a.AppType)
		}
	}
	add(activeApp)
	return out
}
