package usage

import (
	"context"
	"fmt"
	"strconv"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/kit"
	"ccswitch-mobile/internal/view/theme"
)

// OpenWidgetStudio opens the Home Screen Widget preview and configuration sheet.
func (p *Page) OpenWidgetStudio(kind ...string) {
	p.widgetOpen = true
	if len(kind) > 0 {
		switch kind[0] {
		case "strip", "compact", "wide", "expanded":
			p.widgetKind = kind[0]
			return
		}
	}
	if p.widgetKind == "" {
		p.widgetKind = "compact"
	}
}

// CloseWidgetStudio closes the widget studio bottom sheet.
func (p *Page) CloseWidgetStudio() {
	p.widgetOpen = false
}

// Overlay renders active overlays for the usage tab (the Home Widget studio sheet).
func (p *Page) Overlay(c *ui.Context, run kit.Runner) {
	if !p.widgetOpen {
		return
	}
	p.widgetSheet(c, run)
}

func (p *Page) widgetSheet(c *ui.Context, run kit.Runner) {
	k := theme.Tokens(c)
	st := p.api.Settings()
	ws := st.NormalizedWidget()
	conn := p.api.Connection()

	ov := p.api.UsageOverview(ws.Range, ws.AppType)
	if ov == nil {
		ov = p.api.UsageOverview(p.rng, p.appType)
	}

	saveWidget := func(next model.WidgetSettings) {
		cfg := p.api.Settings()
		cfg.Widget = next
		if err := p.api.SaveSettings(cfg); err != nil {
			if p.onToast != nil {
				p.onToast(err.Error(), true)
			}
			return
		}
		run(func() error {
			return p.api.SyncWidget(context.Background())
		}, nil)
	}

	kit.BottomSheet(c, i18n.T("桌面小组件"), p.CloseWidgetStudio, func() {
		// Widget responsive layout tier selector
		kit.Segmented(c, p.widgetKind, []kit.SegmentOption{
			{Value: "strip", Label: i18n.T("横条 4×1")},
			{Value: "compact", Label: i18n.T("紧凑 2×2")},
			{Value: "wide", Label: i18n.T("概览 4×2")},
			{Value: "expanded", Label: i18n.T("展开 4×3")},
		}, func(v string) {
			p.widgetKind = v
		})

		// Live home-screen preview stage with smooth switch transition
		ui.Column(c.Key("widget:stage")).
			Background(k.Track).
			Border(1, k.Hair).
			Radius(theme.RadiusCard).
			Padding(16).
			AlignItems(ui.Center).
			Children(func() {
				ui.Column(c.Key("wprev:" + p.widgetKind)).
					AlignItems(ui.Center).
					FillWidth().
					Transition(theme.SubTabTransition()).
					Children(func() {
						switch p.widgetKind {
						case "strip":
							renderStripWidgetPreview(c, conn, ov, ws)
						case "wide":
							renderWideWidgetPreview(c, conn, ov, ws)
						case "expanded":
							renderExpandedWidgetPreview(c, conn, ov, ws)
						default:
							renderCompactWidgetPreview(c, conn, ov, ws)
						}
					})
			})

		// Time range selector
		ui.Column(c).Gap(6).Children(func() {
			theme.Text(c, theme.TextCaption, i18n.T("统计周期")).TextColor(k.Muted).Padding(0, 2)
			kit.Segmented(c, string(ws.Range), []kit.SegmentOption{
				{Value: string(model.RangeToday), Label: i18n.T("今日")},
				{Value: string(model.Range24h), Label: i18n.T("24h")},
				{Value: string(model.Range7d), Label: i18n.T("7天")},
				{Value: string(model.Range30d), Label: i18n.T("30天")},
				{Value: string(model.RangeAll), Label: i18n.T("全部")},
			}, func(v string) {
				next := ws
				next.Range = model.UsageRangePreset(v)
				saveWidget(next)
			})
		})

		// Primary metric selector
		ui.Column(c).Gap(6).Children(func() {
			theme.Text(c, theme.TextCaption, i18n.T("主指标")).TextColor(k.Muted).Padding(0, 2)
			kit.Segmented(c, ws.Metric, []kit.SegmentOption{
				{Value: "tokens", Label: i18n.T("总 Token")},
				{Value: "cost", Label: i18n.T("预估费用")},
			}, func(v string) {
				next := ws
				next.Metric = v
				saveWidget(next)
			})
		})

		syncNow := func() {
			run(func() error {
				return p.api.SyncWidget(context.Background())
			}, func(err error) {
				if p.onToast == nil {
					return
				}
				if err != nil {
					p.onToast(err.Error(), true)
				} else {
					p.onToast(i18n.T("已同步小组件数据"), false)
				}
			})
		}

		if p.api.CanPinWidget() {
			ui.Row(c).Gap(8).Children(func() {
				kit.SecondaryButton(c, i18n.T("同步小组件"), "refresh", syncNow).Grow(1)
				kit.PrimaryButton(c, i18n.T("添加到桌面"), func() {
					pinKind := "compact"
					if p.widgetKind == "wide" || p.widgetKind == "expanded" {
						pinKind = "wide"
					}
					var pinned bool
					run(func() error {
						var err error
						pinned, err = p.api.RequestPinWidget(pinKind)
						return err
					}, func(err error) {
						if p.onToast == nil {
							return
						}
						switch {
						case err != nil:
							p.onToast(err.Error(), true)
						case pinned:
							p.onToast(i18n.T("已请求添加到桌面，请在系统弹窗中确认"), false)
						default:
							p.onToast(i18n.T("当前桌面启动器不支持一键添加，请长按桌面空白处从「小组件」添加"), true)
						}
					})
				}).Grow(1)
			})
		} else {
			kit.PrimaryButton(c, i18n.T("同步小组件"), syncNow)
			theme.Text(c, theme.TextMini, i18n.T("长按手机桌面空白处 › 小组件 › 选择 CC Switch 亦可手动添加。")).
				TextColor(k.Muted).TextAlign(ui.Center)
		}
	})
}

func renderStripWidgetPreview(c *ui.Context, conn model.ConnectionState, ov *model.UsageOverview, ws model.WidgetSettings) {
	k := theme.Tokens(c)
	costMode := ws.Metric == "cost"
	barCol := k.Accent
	if costMode {
		barCol = k.ChartAlt
	}
	dotCol := k.Warn
	if conn.Status == "online" {
		dotCol = k.Ok
	} else if conn.Status == "disconnected" {
		dotCol = k.Muted
	}
	tokensTxt, costTxt, _, _ := previewStats(ov)
	heroLabel, heroVal := i18n.T("总 Token"), tokensTxt
	secLabel, secVal, secCol := i18n.T("预估费用"), costTxt, k.ChartAlt
	if costMode {
		heroLabel, heroVal = i18n.T("预估费用"), costTxt
		secLabel, secVal, secCol = i18n.T("总 Token"), tokensTxt, k.Text
	}

	card := ui.Row(c.Key("preview:strip")).
		FillWidth().
		Background(k.Card).
		Border(1, k.Hair).
		Radius(theme.RadiusCard).
		Padding(10, 12).
		AlignItems(ui.Center).
		Gap(10)
	theme.Elevate(c, card, theme.ElevCard)
	card.Children(func() {
		ui.Box(c).Size(7, 7).Radius(theme.RadiusFull).Background(dotCol).Shrink(0)
		ui.Column(c).Grow(1).Basis(0).Gap(1).MinWidth(0).Children(func() {
			theme.Text(c, theme.TextMini, heroLabel).TextColor(k.AccentText).FontWeight(600).SingleLine()
			theme.Num(c, theme.TextNumber, heroVal).TextColor(k.Text).FontWeight(700).SingleLine()
		})
		ui.Column(c).Grow(1).Basis(0).Gap(1).MinWidth(0).Children(func() {
			theme.Text(c, theme.TextMini, secLabel).TextColor(k.Muted).SingleLine()
			theme.Num(c, theme.TextSection, secVal).TextColor(secCol).FontWeight(700).SingleLine()
		})
		ui.Box(c).Width(56).Shrink(0).Children(func() {
			drawMiniSparkline(c, ov, costMode, barCol, 30)
		})
		kit.Badge(c, rangeChipLabel(ws.Range), kit.BadgeAccent)
		ui.Box(c).Size(20, 20).Radius(theme.RadiusFull).Background(k.Track).Center().Shrink(0).Children(func() {
			ui.Icon(c, kit.IconSVG("refresh")).Size(11, 11).TextColor(k.Muted)
		})
	})
}

func renderCompactWidgetPreview(c *ui.Context, conn model.ConnectionState, ov *model.UsageOverview, ws model.WidgetSettings) {
	k := theme.Tokens(c)
	costMode := ws.Metric == "cost"
	barCol := k.Accent
	if costMode {
		barCol = k.ChartAlt
	}
	dotCol := k.Warn
	if conn.Status == "online" {
		dotCol = k.Ok
	} else if conn.Status == "disconnected" {
		dotCol = k.Muted
	}
	host := conn.DeviceName
	if host == "" {
		host = "CC Switch"
	}

	tokensTxt, costTxt, reqTxt, hitTxt := previewStats(ov)
	heroLabel := i18n.T("总 Token")
	heroVal := tokensTxt
	leftFoot := costTxt
	rightFoot := fmt.Sprintf("%s %s", i18n.T("命中"), hitTxt)
	rightCol := k.ChartAlt
	if costMode {
		heroLabel = i18n.T("预估费用")
		heroVal = costTxt
		leftFoot = tokensTxt
		rightFoot = fmt.Sprintf("%s %s", i18n.T("请求"), reqTxt)
		rightCol = k.AccentText
	}

	card := ui.Column(c.Key("preview:compact")).
		Width(188).
		Background(k.Card).
		Border(1, k.Hair).
		Radius(theme.RadiusCard).
		Padding(14).
		Gap(6)
	theme.Elevate(c, card, theme.ElevCard)
	card.Children(func() {
		// Header row
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(4).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(5).Shrink(1).MinWidth(0).Children(func() {
				ui.Box(c).Size(7, 7).Radius(theme.RadiusFull).Background(dotCol).Shrink(0)
				theme.Text(c, theme.TextMini, host).TextColor(k.Muted).SingleLine().Shrink(1).MinWidth(0)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(0).Children(func() {
				kit.Badge(c, rangeChipLabel(ws.Range), kit.BadgeAccent)
				ui.Box(c).Size(18, 18).Radius(theme.RadiusFull).Background(k.Track).Center().Children(func() {
					ui.Icon(c, kit.IconSVG("refresh")).Size(10, 10).TextColor(k.Muted)
				})
			})
		})

		// Hero metric
		ui.Column(c).Gap(1).Padding(2, 0).Children(func() {
			theme.Text(c, theme.TextMini, heroLabel).TextColor(k.Muted).SingleLine()
			theme.Num(c, theme.TextHeroNum, heroVal).TextColor(k.Text).SingleLine()
		})

		// 7-bar rounded sparkline
		drawMiniSparkline(c, ov, costMode, barCol, 48)

		// Footer
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			theme.Num(c, theme.TextMini, leftFoot).TextColor(k.Muted).SingleLine()
			theme.Num(c, theme.TextMini, rightFoot).TextColor(rightCol).FontWeight(600).SingleLine()
		})
	})
}

func renderWideWidgetPreview(c *ui.Context, conn model.ConnectionState, ov *model.UsageOverview, ws model.WidgetSettings) {
	k := theme.Tokens(c)
	costMode := ws.Metric == "cost"
	barCol := k.Accent
	if costMode {
		barCol = k.ChartAlt
	}
	dotCol := k.Warn
	if conn.Status == "online" {
		dotCol = k.Ok
	} else if conn.Status == "disconnected" {
		dotCol = k.Muted
	}
	host := conn.DeviceName
	if host == "" {
		host = "CC Switch"
	}
	tokensTxt, costTxt, reqTxt, hitTxt := previewStats(ov)
	pill := rangeChipLabel(ws.Range)
	if ws.AppType != "" && ws.AppType != "all" {
		pill += " · " + displayApp(ws.AppType)
	}

	card := ui.Column(c.Key("preview:wide")).
		FillWidth().
		Background(k.Card).
		Border(1, k.Hair).
		Radius(theme.RadiusCard).
		Padding(14).
		Gap(10)
	theme.Elevate(c, card, theme.ElevCard)
	card.Children(func() {
		// Header row
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
				ui.Box(c).Size(7, 7).Radius(theme.RadiusFull).Background(dotCol).Shrink(0)
				theme.Text(c, theme.TextCaption, host).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				if ws.AppType != "" && ws.AppType != "all" {
					kit.AppGlyph(c, ws.AppType, 13)
				}
				kit.Badge(c, pill, kit.BadgeAccent)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				status := kit.FormatRelativeMs(conn.LastSyncAt)
				if conn.Status != "online" {
					status = i18n.T("离线快照")
				}
				theme.Num(c, theme.TextMini, status).TextColor(k.Muted).SingleLine()
				ui.Box(c).Size(20, 20).Radius(theme.RadiusFull).Background(k.Track).Center().Children(func() {
					ui.Icon(c, kit.IconSVG("refresh")).Size(11, 11).TextColor(k.Muted)
				})
			})
		})

		// Body split: 2x2 metrics | trend + top model
		ui.Row(c).Gap(12).AlignItems(ui.Stretch).Children(func() {
			ui.Grid(c).Grow(1).Basis(0).ColumnTracks(ui.Fr(1), ui.Fr(1)).GapX(8).GapY(8).Children(func() {
				miniMetric(c, i18n.T("总 Token"), tokensTxt, k.Text, !costMode)
				miniMetric(c, i18n.T("预估费用"), costTxt, k.ChartAlt, costMode)
				miniMetric(c, i18n.T("请求次数"), reqTxt, k.Text, false)
				miniMetric(c, i18n.T("缓存命中"), hitTxt, k.ChartCache, false)
			})

			ui.Box(c).Width(1).Background(k.Hair)

			ui.Column(c).Grow(1).Basis(0).Gap(6).Justify(ui.SpaceBetween).Children(func() {
				drawMiniSparkline(c, ov, costMode, barCol, 50)
				if ov != nil && len(ov.Trends) > 0 {
					last := len(ov.Trends) - 1
					if last > 6 {
						first := last - 6
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							theme.Num(c, theme.TextMini, shortDate(ov.Trends[first].Date)).TextColor(k.Muted)
							theme.Num(c, theme.TextMini, shortDate(ov.Trends[last].Date)).TextColor(k.Muted)
						})
					} else {
						ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
							theme.Num(c, theme.TextMini, shortDate(ov.Trends[0].Date)).TextColor(k.Muted)
							if last > 0 {
								theme.Num(c, theme.TextMini, shortDate(ov.Trends[last].Date)).TextColor(k.Muted)
							}
						})
					}
				}
				if ov != nil && len(ov.Models) > 0 && ov.Summary.RealTotalTokens > 0 {
					top := ov.Models[0]
					share := float32(float64(top.TotalTokens) / float64(ov.Summary.RealTotalTokens))
					if share > 1 {
						share = 1
					}
					ui.Column(c).Gap(3).Children(func() {
						ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(4).Children(func() {
							ui.Row(c).AlignItems(ui.Center).Gap(4).Shrink(1).MinWidth(0).Children(func() {
								if modelIcon := kit.ResolveModelIcon(top.Model); modelIcon != "" {
									kit.BrandIconBox(c, modelIcon, top.Model, 15, 4)
								}
								theme.Text(c, theme.TextMini, top.Model).TextColor(k.Muted).SingleLine().Shrink(1).MinWidth(0)
							})
							theme.Num(c, theme.TextMini, fmt.Sprintf("%.0f%%", share*100)).TextColor(k.Text).FontWeight(600).Shrink(0)
						})
						ui.Box(c).Height(5).Draw(func(pt *ui.Painter, r ui.Rect) {
							pt.Fill(r, k.Track, r.H/2)
							if share > 0 {
								fw := r.W * share
								if fw < r.H {
									fw = r.H
								}
								pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, k.ChartAlt, r.H/2)
							}
						})
					})
				}
			})
		})
	})
}

func renderExpandedWidgetPreview(c *ui.Context, conn model.ConnectionState, ov *model.UsageOverview, ws model.WidgetSettings) {
	k := theme.Tokens(c)
	costMode := ws.Metric == "cost"
	barCol := k.Accent
	if costMode {
		barCol = k.ChartAlt
	}
	dotCol := k.Warn
	if conn.Status == "online" {
		dotCol = k.Ok
	} else if conn.Status == "disconnected" {
		dotCol = k.Muted
	}
	host := conn.DeviceName
	if host == "" {
		host = "CC Switch"
	}
	tokensTxt, costTxt, reqTxt, hitTxt := previewStats(ov)
	pill := rangeChipLabel(ws.Range)
	if ws.AppType != "" && ws.AppType != "all" {
		pill += " · " + displayApp(ws.AppType)
	}

	card := ui.Column(c.Key("preview:expanded")).
		FillWidth().
		Background(k.Card).
		Border(1, k.Hair).
		Radius(theme.RadiusCard).
		Padding(14).
		Gap(10)
	theme.Elevate(c, card, theme.ElevCard)
	card.Children(func() {
		// Header row
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
				ui.Box(c).Size(7, 7).Radius(theme.RadiusFull).Background(dotCol).Shrink(0)
				theme.Text(c, theme.TextCaption, host).FontWeight(600).SingleLine().Shrink(1).MinWidth(0)
				kit.Badge(c, pill, kit.BadgeAccent)
			})
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
				status := kit.FormatRelativeMs(conn.LastSyncAt)
				if conn.Status != "online" {
					status = i18n.T("离线快照")
				}
				theme.Num(c, theme.TextMini, status).TextColor(k.Muted).SingleLine()
				ui.Box(c).Size(20, 20).Radius(theme.RadiusFull).Background(k.Track).Center().Children(func() {
					ui.Icon(c, kit.IconSVG("refresh")).Size(11, 11).TextColor(k.Muted)
				})
			})
		})

		// 2x2 metrics with sub-captions
		ui.Grid(c).ColumnTracks(ui.Fr(1), ui.Fr(1)).GapX(10).GapY(8).Children(func() {
			miniMetric(c, i18n.T("总 Token"), tokensTxt, k.Text, !costMode)
			miniMetric(c, i18n.T("预估费用"), costTxt, k.ChartAlt, costMode)
			miniMetric(c, i18n.T("请求次数"), reqTxt, k.Text, false)
			miniMetric(c, i18n.T("缓存命中"), hitTxt, k.ChartCache, false)
		})

		ui.Box(c).Height(1).Background(k.Hair)

		// Full-width trend chart + ticks
		ui.Column(c).Gap(4).Children(func() {
			drawMiniSparkline(c, ov, costMode, barCol, 64)
			if ov != nil && len(ov.Trends) > 0 {
				pts := ov.Trends
				if len(pts) > 7 {
					pts = pts[len(pts)-7:]
				}
				ui.Row(c).Justify(ui.SpaceBetween).Children(func() {
					theme.Num(c, theme.TextMini, shortDate(pts[0].Date)).TextColor(k.Muted)
					if len(pts) > 2 {
						theme.Num(c, theme.TextMini, shortDate(pts[len(pts)/2].Date)).TextColor(k.Muted)
					}
					if len(pts) > 1 {
						theme.Num(c, theme.TextMini, shortDate(pts[len(pts)-1].Date)).TextColor(k.Muted)
					}
				})
			}
		})

		// Full-width top model bar
		if ov != nil && len(ov.Models) > 0 && ov.Summary.RealTotalTokens > 0 {
			top := ov.Models[0]
			share := float32(float64(top.TotalTokens) / float64(ov.Summary.RealTotalTokens))
			if share > 1 {
				share = 1
			}
			ui.Column(c).Gap(4).Children(func() {
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(5).Shrink(1).MinWidth(0).Children(func() {
						if modelIcon := kit.ResolveModelIcon(top.Model); modelIcon != "" {
							kit.BrandIconBox(c, modelIcon, top.Model, 16, 4)
						}
						theme.Text(c, theme.TextMini, top.Model).TextColor(k.Muted).SingleLine().Shrink(1).MinWidth(0)
					})
					theme.Num(c, theme.TextMini, fmt.Sprintf("%.0f%%", share*100)).TextColor(k.Text).FontWeight(600).Shrink(0)
				})
				ui.Box(c).Height(6).Draw(func(pt *ui.Painter, r ui.Rect) {
					pt.Fill(r, k.Track, r.H/2)
					if share > 0 {
						fw := r.W * share
						if fw < r.H {
							fw = r.H
						}
						pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: fw, H: r.H}, k.ChartAlt, r.H/2)
					}
				})
			})
		}
	})
}

func miniMetric(c *ui.Context, label, value string, valCol ui.Color, active bool) {
	k := theme.Tokens(c)
	lblCol := k.Muted
	if active {
		lblCol = k.AccentText
	}
	ui.Column(c).Gap(1).MinWidth(0).Children(func() {
		theme.Text(c, theme.TextMini, label).TextColor(lblCol).SingleLine()
		theme.Num(c, theme.TextSection, value).TextColor(valCol).FontWeight(700).SingleLine()
	})
}

func drawMiniSparkline(c *ui.Context, ov *model.UsageOverview, costMode bool, barCol ui.Color, height float32) {
	k := theme.Tokens(c)
	var vals []float64
	if ov != nil && len(ov.Trends) > 0 {
		pts := ov.Trends
		if len(pts) > 7 {
			pts = pts[len(pts)-7:]
		}
		vals = make([]float64, len(pts))
		for i, pt := range pts {
			if costMode {
				vals[i], _ = strconv.ParseFloat(pt.TotalCost, 64)
			} else {
				vals[i] = float64(pt.TotalTokens)
			}
		}
	}
	maxVal := 0.0
	for _, v := range vals {
		if v > maxVal {
			maxVal = v
		}
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	ui.Box(c).Height(height).Draw(func(pt *ui.Painter, r ui.Rect) {
		if r.W <= 0 || r.H <= 0 {
			return
		}
		baseY := r.Y + r.H - 1
		pt.Fill(ui.Rect{X: r.X, Y: baseY, W: r.W, H: 1}, k.Hair, 0)
		if len(vals) == 0 {
			return
		}
		slotW := r.W / float32(len(vals))
		barW := slotW * 0.62
		if barW > 18 {
			barW = 18
		}
		if barW < 4 {
			barW = 4
		}
		plotH := r.H - 4
		for i, v := range vals {
			bh := float32((v / maxVal) * float64(plotH))
			x := r.X + float32(i)*slotW + (slotW-barW)/2
			if v <= 0 {
				bh = 2
				y := baseY - bh
				pt.Fill(ui.Rect{X: x, Y: y, W: barW, H: bh}, k.Track, barW/3)
			} else {
				if bh < 4 {
					bh = 4
				}
				y := baseY - bh
				barEnd := k.AccentEnd
				if costMode {
					barEnd = k.ChartAltEnd
				}
				pt.FillGradient(ui.Rect{X: x, Y: y, W: barW, H: bh}, theme.LinearGrad(barCol, barEnd, 180), barW/3)
			}
		}
	})
}

func previewStats(ov *model.UsageOverview) (tokens, cost, reqs, hit string) {
	if ov == nil {
		return "—", "—", "—", "—"
	}
	costVal, _ := strconv.ParseFloat(ov.Summary.TotalCost, 64)
	return theme.FmtCompactTokens(ov.Summary.RealTotalTokens),
		theme.FmtCost(costVal, ov.Currency, ov.ExchangeRates),
		fmt.Sprintf("%d", ov.Summary.TotalRequests),
		fmt.Sprintf("%.1f%%", ov.Summary.CacheHitRate*100)
}

func rangeChipLabel(r model.UsageRangePreset) string {
	switch r {
	case model.RangeToday:
		return i18n.T("今日")
	case model.Range24h:
		return i18n.T("24h")
	case model.Range14d:
		return i18n.T("14天")
	case model.Range30d:
		return i18n.T("30天")
	case model.RangeAll:
		return i18n.T("全部")
	default:
		return i18n.T("7天")
	}
}
