package kit

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/theme"
)

// Runner runs work in the background and delivers done on the UI thread.
// A nil done uses the default error toast.
type Runner func(work func() error, done func(error))

// Card creates a rounded elevated data card.
func Card(c *ui.Context) ui.Element {
	k := theme.Tokens(c)
	el := ui.Column(c).
		Background(k.Card).
		Radius(theme.RadiusCard).
		Padding(theme.CardPad).
		Gap(10)
	return theme.Elevate(c, el, theme.ElevCard)
}

// BadgeTone picks semantic badge styling.
type BadgeTone uint8

const (
	BadgeNeutral BadgeTone = iota
	BadgeAccent
	BadgeOk
	BadgeWarn
	BadgeBad
	BadgeTeal
	BadgeIndigo
)

// Badge renders a compact pill label.
func Badge(c *ui.Context, text string, tone BadgeTone) ui.Element {
	k := theme.Tokens(c)
	bg, fg := k.Track, k.Muted
	switch tone {
	case BadgeAccent:
		bg, fg = k.AccentSoft, k.AccentText
	case BadgeOk:
		bg, fg = k.OkSoft, k.OkText
	case BadgeWarn:
		bg, fg = k.WarnSoft, k.WarnText
	case BadgeBad:
		bg, fg = k.BadSoft, k.BadText
	case BadgeTeal:
		bg, fg = k.ChartAltSoft, k.ChartAltText
	case BadgeIndigo:
		bg, fg = k.ChartCacheSoft, k.ChartCacheText
	}
	return ui.Box(c).
		Background(bg).
		Radius(theme.RadiusFull).
		Padding(3, 9).
		Shrink(0).
		Children(func() {
			theme.Text(c, theme.TextMini, text).TextColor(fg).FontWeight(600).SingleLine()
		})
}

// IconBox renders a tinted rounded container holding a centered icon.
func IconBox(c *ui.Context, icon string, size, iconSz, radius float32, bg, fg ui.Color) ui.Element {
	return ui.Box(c).
		Size(size, size).
		Radius(radius).
		Background(bg).
		Center().
		Shrink(0).
		Children(func() {
			ui.Icon(c, IconSVG(icon)).Size(iconSz, iconSz).TextColor(fg)
		})
}

// PrimaryButton renders a filled accent gradient pill CTA (>= 44pt tall).
func PrimaryButton(c *ui.Context, label string, onClick func()) ui.Element {
	k := theme.Tokens(c)
	btn := ui.ButtonBase(c).
		Height(theme.ControlHigh).
		Padding(0, 18).
		Radius(theme.RadiusFull).
		LinearGradient(theme.LinearGrad(k.Accent, k.AccentEnd, 135)).
		TextColor(k.OnAccent).
		Row().
		AlignItems(ui.Center).
		Justify(ui.Center).
		Cursor(ui.CursorPointer).
		Label(label)
	theme.Elevate(c, btn, theme.ElevButton)
	pressed := btn.Pressed()
	theme.PressScale(btn, pressed, 0.97)
	if pressed {
		btn.Opacity(0.92)
	}
	btn.Children(func() {
		theme.Text(c, theme.TextControl, label).TextColor(k.OnAccent).FontWeight(600).SingleLine()
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// SecondaryButton renders a neutral track pill button (>= 44pt tall).
func SecondaryButton(c *ui.Context, label string, icon string, onClick func()) ui.Element {
	k := theme.Tokens(c)
	btn := ui.ButtonBase(c).
		Height(theme.ControlHigh).
		MinWidth(68).
		Padding(0, 14).
		Radius(theme.RadiusFull).
		Background(k.Track).
		Border(1, k.Hair).
		TextColor(k.Text).
		Row().
		AlignItems(ui.Center).
		Justify(ui.Center).
		Gap(6).
		Cursor(ui.CursorPointer).
		Label(label)
	pressed := btn.Pressed()
	theme.PressScale(btn, pressed, 0.97)
	if pressed {
		btn.Opacity(0.84)
	}
	btn.Children(func() {
		if icon != "" {
			ui.Icon(c, IconSVG(icon)).Size(theme.InlineIconSz, theme.InlineIconSz)
		}
		theme.Text(c, theme.TextControl, label).TextColor(k.Text).SingleLine()
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// IconButton renders a 44×44 touch-friendly icon-only button.
func IconButton(c *ui.Context, icon, label string, onClick func()) ui.Element {
	return iconButton(c, icon, label, false, onClick)
}

// SurfaceIconButton renders a 44×44 touch target with a subtle 34×34 circular fill for top-bar actions.
func SurfaceIconButton(c *ui.Context, icon, label string, onClick func()) ui.Element {
	return iconButton(c, icon, label, true, onClick)
}

func iconButton(c *ui.Context, icon, label string, surface bool, onClick func()) ui.Element {
	k := theme.Tokens(c)
	btn := ui.ButtonBase(c).
		Size(theme.TouchMin, theme.TouchMin).
		Radius(theme.RadiusFull).
		Center().
		Shrink(0).
		TextColor(k.Nav).
		Cursor(ui.CursorPointer).
		Label(label)
	pressed := btn.Pressed()
	theme.PressScale(btn, pressed, 0.92)
	btn.Children(func() {
		circle := ui.Box(c).Size(34, 34).Radius(theme.RadiusFull).Center()
		if surface {
			circle.Background(k.Card).Border(1, k.CardBorder)
			if pressed {
				circle.Background(k.Track)
			}
		} else if pressed {
			circle.Background(k.Track)
		}
		circle.Children(func() {
			ui.Icon(c, IconSVG(icon)).Size(18, 18)
		})
	})
	if btn.Clicked() && onClick != nil {
		onClick()
	}
	return btn
}

// HostPill renders the top-bar connected desktop status pill with a soft glowing status ring.
func HostPill(c *ui.Context, conn model.ConnectionState, onTap func()) ui.Element {
	k := theme.Tokens(c)
	dot := k.Muted
	halo := k.Hair
	label := i18n.T("未连接设备")
	bg := k.Track
	border := k.Hair
	fg := k.Muted
	switch conn.Status {
	case "online":
		dot = k.Ok
		halo = k.OkSoft
		bg = k.Card
		border = k.CardBorder
		fg = k.Text
		if conn.LatencyMs > 0 {
			label = fmt.Sprintf("%s · %dms", shortName(conn.DeviceName, 12), conn.LatencyMs)
		} else {
			label = shortName(conn.DeviceName, 14)
		}
	case "connecting":
		dot = k.Warn
		halo = k.WarnSoft
		bg = k.WarnSoft
		border = k.Line
		fg = k.WarnText
		label = i18n.T("连接中…")
	case "offline":
		dot = k.Warn
		halo = k.WarnSoft
		bg = k.WarnSoft
		border = k.Line
		fg = k.WarnText
		if conn.HasCache {
			label = i18n.T("离线快照")
		} else {
			label = shortName(conn.DeviceName, 12)
		}
	}
	btn := ui.ButtonBase(c).
		Height(36).
		Padding(0, 12, 0, 10).
		Radius(theme.RadiusFull).
		Background(bg).
		Border(1, border).
		Row().
		AlignItems(ui.Center).
		Gap(7).
		Cursor(ui.CursorPointer).
		Label(label)
	if conn.Status == "online" {
		theme.Elevate(c, btn, theme.ElevButton)
	}
	theme.PressScale(btn, btn.Pressed(), 0.97)
	btn.Children(func() {
		ui.Box(c).Size(13, 13).Radius(theme.RadiusFull).Background(halo).Center().Shrink(0).Children(func() {
			ui.Box(c).Size(7, 7).Radius(theme.RadiusFull).Background(dot)
		})
		theme.Num(c, theme.TextCaption, label).TextColor(fg).SingleLine().FontWeight(500)
	})
	if btn.Clicked() && onTap != nil {
		onTap()
	}
	return btn
}

func shortName(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}

// SegmentOption is one choice in Segmented.
type SegmentOption struct {
	Value string
	Label string
}

// Segmented renders a pill segmented control with a spring-animated sliding thumb.
func Segmented(c *ui.Context, selected string, options []SegmentOption, onSelect func(string)) {
	k := theme.Tokens(c)
	selIdx := 0
	for i, opt := range options {
		if opt.Value == selected {
			selIdx = i
			break
		}
	}
	n := len(options)

	ui.Row(c).
		Background(k.Track).
		Border(1, k.Hair).
		Radius(theme.RadiusFull).
		Padding(3).
		Children(func() {
			track := ui.Row(c.Key("seg:track")).
				Grow(1).
				Role(ui.RoleRadioGroup)
			pos := track.AnimateTo("thumb", float32(selIdx), theme.SpringSnappy)
			if n > 0 {
				track.Draw(func(pt *ui.Painter, r ui.Rect) {
					slotW := r.W / float32(n)
					inset := float32(1)
					pr := ui.Rect{
						X: r.X + pos*slotW + inset,
						Y: r.Y,
						W: slotW - inset*2,
						H: r.H,
					}
					if pr.W <= 0 || pr.H <= 0 {
						return
					}
					rad := pr.H / 2
					if !k.Dark {
						pt.Shadow(pr, rad, 0, 1, 3, 0, k.GridLine)
					}
					pt.Fill(pr, k.Card, rad)
					pt.Stroke(pr, k.CardBorder, rad, 1)
				})
			}
			track.Children(func() {
				for _, opt := range options {
					active := opt.Value == selected
					btn := ui.ButtonBase(c.Key("seg:" + opt.Value)).
						Grow(1).
						Basis(0).
						Height(34).
						Radius(theme.RadiusFull).
						Center().
						Cursor(ui.CursorPointer).
						Role(ui.RoleRadio).
						Label(opt.Label)
					fg := k.Muted
					weight := 500
					if active {
						fg = k.Text
						weight = 600
					}
					btn.Children(func() {
						theme.Text(c, theme.TextCaption, opt.Label).TextColor(fg).FontWeight(weight).SingleLine()
					})
					if btn.Clicked() && onSelect != nil {
						onSelect(opt.Value)
					}
				}
			})
		})
}

// QuotaBar renders a two-row full-width quota meter with gradient fill and haloed pace tick.
func QuotaBar(c *ui.Context, row model.QuotaRow, quotaDisplay string, showPace bool) {
	k := theme.Tokens(c)
	if row.LeftPercent == nil && row.UsedPercent == nil {
		// Value-only row (e.g. Balance / Bonus / Unlimited).
		ui.Row(c).
			AlignItems(ui.Center).
			Justify(ui.SpaceBetween).
			Gap(8).
			Background(k.Track).
			Radius(theme.RadiusSm).
			Padding(7, 10).
			Children(func() {
				theme.Text(c, theme.TextCaption, row.Label).TextColor(k.Muted).Shrink(0)
				theme.Num(c, theme.TextBodyStrong, row.ValueText).TextColor(k.Text).SingleLine()
			})
		return
	}

	left := 0.0
	used := 0.0
	if row.LeftPercent != nil {
		left = clamp(*row.LeftPercent, 0, 100)
		used = 100 - left
	} else if row.UsedPercent != nil {
		used = clamp(*row.UsedPercent, 0, 100)
		left = 100 - used
	}

	showUsed := quotaDisplay == "used"
	fillFrac := float32(left / 100.0)
	pctText := i18n.Tf("余 %.0f%%", left)
	if showUsed {
		fillFrac = float32(used / 100.0)
		pctText = i18n.Tf("用 %.0f%%", used)
	}
	if row.Exhausted {
		pctText = i18n.T("额度用尽")
	}

	barStart, barEnd := k.Ok, k.OkEnd
	pctColor := k.OkText
	if row.Exhausted {
		barStart, barEnd = k.Bad, k.BadEnd
		pctColor = k.BadText
	} else if row.Warn {
		barStart, barEnd = k.Warn, k.WarnEnd
		pctColor = k.WarnText
	}

	// Compute elapsed-time pace tick (0..1) if windowSeconds & resetsAt are available.
	paceFrac := float32(-1)
	if showPace && row.WindowSeconds > 0 && row.ResetsAt != "" {
		if resetAt, err := time.Parse(time.RFC3339, row.ResetsAt); err == nil {
			rem := time.Until(resetAt).Seconds()
			win := float64(row.WindowSeconds)
			if rem > 0 && rem <= win {
				elapsed := (win - rem) / win
				if showUsed {
					paceFrac = float32(clamp(elapsed, 0.02, 0.98))
				} else {
					paceFrac = float32(clamp(1.0-elapsed, 0.02, 0.98))
				}
			}
		}
	}

	countdown := formatResetCompact(row.ResetsAt)

	ui.Column(c).Gap(5).Children(func() {
		// Row 1: Label + optional value | colored pct + countdown
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(1).MinWidth(0).Children(func() {
				theme.Text(c, theme.TextCaption, row.Label).TextColor(k.Text).FontWeight(500).SingleLine()
				if row.ValueText != "" {
					theme.Num(c, theme.TextMini, row.ValueText).TextColor(k.Muted).SingleLine()
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(8).Shrink(0).Children(func() {
				theme.Num(c, theme.TextCaption, pctText).TextColor(pctColor).FontWeight(600).SingleLine()
				if countdown != "" {
					theme.Num(c, theme.TextMini, countdown).TextColor(k.Muted).SingleLine()
				}
			})
		})

		// Row 2: Full-width rounded gradient bar with haloed pace tick
		barBox := ui.Box(c.Key("qbar:" + row.Key + ":" + row.Label)).Height(12)
		animFill := barBox.AnimateTo("fill", fillFrac, theme.SpringSmooth)
		if animFill < 0 {
			animFill = 0
		}
		if animFill > 1 {
			animFill = 1
		}
		barBox.Draw(func(pt *ui.Painter, r ui.Rect) {
			trackH := float32(8.5)
			y := r.Y + (r.H-trackH)/2
			pt.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: trackH}, k.Track, trackH/2)
			fw := r.W * animFill
			if animFill > 0.004 && fw > 0 {
				if fw < trackH {
					fw = trackH
				}
				if fw > r.W {
					fw = r.W
				}
				pt.FillGradient(ui.Rect{X: r.X, Y: y, W: fw, H: trackH}, theme.LinearGrad(barStart, barEnd, 90), trackH/2)
			}
			if paceFrac >= 0 {
				px := r.X + r.W*paceFrac
				// Outer halo keeps the pace tick crisp over both filled and empty segments.
				pt.Fill(ui.Rect{X: px - 2, Y: y - 2, W: 4, H: trackH + 4}, k.PaceHalo, 2)
				pt.Fill(ui.Rect{X: px - 1, Y: y - 1.5, W: 2, H: trackH + 3}, k.PaceTick, 1)
			}
		})
	})
}

func formatResetCompact(iso string) string {
	if iso == "" {
		return ""
	}
	at, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return ""
	}
	diff := time.Until(at)
	if diff <= 0 {
		return ""
	}
	mins := int(math.Max(1, math.Floor(diff.Minutes())))
	days := mins / 1440
	hours := (mins % 1440) / 60
	rem := mins % 60
	if days > 0 {
		if hours > 0 {
			return fmt.Sprintf("%dd%dh", days, hours)
		}
		return fmt.Sprintf("%dd", days)
	}
	if hours > 0 {
		if rem > 0 {
			return fmt.Sprintf("%dh%dm", hours, rem)
		}
		return fmt.Sprintf("%dh", hours)
	}
	return fmt.Sprintf("%dm", rem)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// BottomSheet renders an animated mobile bottom sheet dialog over a fading dimmed scrim.
func BottomSheet(c *ui.Context, title string, onClose func(), body func()) {
	k := theme.Tokens(c)
	_, _, safeBottom, _ := c.SafeArea()
	ui.Overlay(c, func() {
		scrim := ui.Box(c.Key("sheet:scrim")).
			Absolute().
			Top(0).Left(0).Right(0).Bottom(0).
			Background(k.Scrim).
			Transition(theme.SheetScrimTransition())
		if scrim.Clicked() && onClose != nil {
			onClose()
		}
		wrap := ui.Column(c.Key("sheet:wrap")).
			Absolute().
			Top(0).Left(0).Right(0).Bottom(0).
			Justify(ui.End).
			AlignItems(ui.Stretch).
			ZIndex(1)
		wrap.Children(func() {
			sheet := ui.Column(c.Key("sheet:panel")).
				Background(k.Card).
				Radius(theme.SheetTopRad, theme.SheetTopRad, 0, 0).
				Padding(12, theme.PagePad, 20+safeBottom, theme.PagePad).
				Gap(14).
				Transition(theme.SheetPanelTransition())
			theme.Elevate(c, sheet, theme.ElevPopup)
			sheet.Children(func() {
				// Grabber handle
				ui.Row(c).Justify(ui.Center).Padding(2, 0).Children(func() {
					ui.Box(c).Size(36, 4).Radius(theme.RadiusFull).Background(k.Line)
				})
				ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					theme.Text(c, theme.TextSection, title).FontSize(17).FontWeight(700)
					IconButton(c, "close", i18n.T("关闭"), onClose)
				})
				body()
			})
		})
	})
}

// FormatRelativeMs formats a Unix millisecond timestamp concisely.
func FormatRelativeMs(ms int64) string {
	if ms <= 0 {
		return "—"
	}
	d := time.Since(time.UnixMilli(ms))
	if d < time.Minute {
		return i18n.T("刚刚")
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	}
	return fmt.Sprintf("%dd ago", int(d.Hours()/24))
}
