package theme

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// TextLevel selects a semantic typography tier.
type TextLevel uint8

const (
	TextTitle TextLevel = iota
	TextSection
	TextHeroNum
	TextNumber
	TextBody
	TextBodyStrong
	TextControl
	TextCaption
	TextMini
	TextTabBar
)

// Elevation selects a surface shadow/highlight tier.
type Elevation uint8

const (
	ElevNone Elevation = iota
	ElevCard
	ElevButton
	ElevPopup
)

// Radii and spacing constants (single source of truth).
const (
	RadiusCard   float32 = 20
	RadiusInner  float32 = 14
	RadiusField  float32 = 12
	RadiusFull   float32 = 999
	PagePad      float32 = 16
	CardGap      float32 = 12
	CardPad      float32 = 16
	ControlHigh  float32 = 44
	TouchMin     float32 = 44
	SheetTopRad  float32 = 28
	BottomBarH   float32 = 64
	BarIconSize  float32 = 22
	InlineIconSz float32 = 16
)

// TokenSet holds every color used by the UI.
type TokenSet struct {
	Dark bool

	Bg       ui.Color
	Card     ui.Color
	Track    ui.Color
	Hair     ui.Color
	Line     ui.Color
	Text     ui.Color
	Muted    ui.Color
	Nav      ui.Color
	Selected ui.Color
	Scrim    ui.Color
	Hover    ui.Color

	Accent     ui.Color
	OnAccent   ui.Color
	AccentText ui.Color
	AccentSoft ui.Color
	Focus      ui.Color
	Selection  ui.Color

	Ok       ui.Color
	OkText   ui.Color
	OkSoft   ui.Color
	Warn     ui.Color
	WarnText ui.Color
	WarnSoft ui.Color
	Bad      ui.Color
	BadText  ui.Color
	BadSoft  ui.Color

	ChartAlt   ui.Color
	ChartCache ui.Color
	PaceTick   ui.Color

	Toast   ui.Color
	OnToast ui.Color
}

var lightTokens = TokenSet{
	Dark: false,

	Bg:       ui.Hex("#F6F5F2"),
	Card:     ui.Hex("#FFFFFF"),
	Track:    ui.Hex("#ECEAE4"),
	Hair:     ui.Hex("#E8E5DE"),
	Line:     ui.Hex("#DAD6CC"),
	Text:     ui.Hex("#1C1B19"),
	Muted:    ui.Hex("#64615A"),
	Nav:      ui.Hex("#4F4C46"),
	Selected: ui.Hex("#E5E1D8"),
	Scrim:    ui.RGBA(20, 18, 16, 0.34),
	Hover:    ui.RGBA(28, 27, 25, 0.045),

	Accent:     ui.Hex("#BA4D27"),
	OnAccent:   ui.Hex("#FFFFFF"),
	AccentText: ui.Hex("#A93F1B"),
	AccentSoft: ui.Hex("#FCEEE8"),
	Focus:      ui.Hex("#A93F1B"),
	Selection:  ui.RGBA(200, 86, 46, 0.22),

	Ok:       ui.Hex("#228B56"),
	OkText:   ui.Hex("#176B40"),
	OkSoft:   ui.Hex("#E4F4EB"),
	Warn:     ui.Hex("#C97A16"),
	WarnText: ui.Hex("#8A5008"),
	WarnSoft: ui.Hex("#FBF0DE"),
	Bad:      ui.Hex("#CC3833"),
	BadText:  ui.Hex("#A32420"),
	BadSoft:  ui.Hex("#FCE9E8"),

	ChartAlt:   ui.Hex("#2A7B88"),
	ChartCache: ui.Hex("#5B5EA6"),
	PaceTick:   ui.RGBA(28, 27, 25, 0.65),

	Toast:   ui.Hex("#23221F"),
	OnToast: ui.Hex("#FFFFFF"),
}

var darkTokens = TokenSet{
	Dark: true,

	Bg:       ui.Hex("#101114"),
	Card:     ui.Hex("#191B20"),
	Track:    ui.Hex("#24272E"),
	Hair:     ui.Hex("#262930"),
	Line:     ui.Hex("#323640"),
	Text:     ui.Hex("#F3F2EE"),
	Muted:    ui.Hex("#9E9B93"),
	Nav:      ui.Hex("#C5C2BA"),
	Selected: ui.Hex("#2B2E37"),
	Scrim:    ui.RGBA(0, 0, 0, 0.58),
	Hover:    ui.RGBA(255, 255, 255, 0.04),

	Accent:     ui.Hex("#E4744B"),
	OnAccent:   ui.Hex("#141210"),
	AccentText: ui.Hex("#F49B7A"),
	AccentSoft: ui.Hex("#332019"),
	Focus:      ui.Hex("#F49B7A"),
	Selection:  ui.RGBA(228, 116, 75, 0.35),

	Ok:       ui.Hex("#3DC47C"),
	OkText:   ui.Hex("#7AE0A8"),
	OkSoft:   ui.Hex("#183024"),
	Warn:     ui.Hex("#F0A63E"),
	WarnText: ui.Hex("#F5C478"),
	WarnSoft: ui.Hex("#332818"),
	Bad:      ui.Hex("#F0645E"),
	BadText:  ui.Hex("#F79D99"),
	BadSoft:  ui.Hex("#381F1F"),

	ChartAlt:   ui.Hex("#52B7C7"),
	ChartCache: ui.Hex("#8F93E0"),
	PaceTick:   ui.RGBA(243, 242, 238, 0.85),

	Toast:   ui.Hex("#34363E"),
	OnToast: ui.Hex("#FFFFFF"),
}

// TokensFor returns the palette for dark/light appearance.
func TokensFor(dark bool) *TokenSet {
	if dark {
		return &darkTokens
	}
	return &lightTokens
}

// Tokens returns the current window's TokenSet.
func Tokens(c *ui.Context) *TokenSet {
	return TokensFor(c.Theme().Dark)
}

// ApplyTheme injects the design system colors into MyGo's theme for this window.
func ApplyTheme(c *ui.Context) {
	dark := c.Theme().Dark
	k := TokensFor(dark)
	base := ui.LightTheme()
	if dark {
		base = ui.DarkTheme()
	}
	t := base.WithAccent(k.Accent)
	t.AccentText = k.OnAccent
	t.Focus = k.Focus
	t.Selection = k.Selection
	t.Background = k.Bg
	t.Surface = k.Card
	t.SurfaceHover = k.Hover.Over(k.Card)
	t.SurfacePressed = k.Hover.Over(t.SurfaceHover)
	t.Text = k.Text
	t.TextMuted = k.Muted
	t.Border = k.Line
	t.Success = k.Ok
	t.Warning = k.Warn
	t.Danger = k.Bad
	t.Inverse = k.Toast
	t.InverseText = k.OnToast
	t.Radius = RadiusField
	c.SetTheme(t)
}

// TextStyle returns font size and weight for a semantic level.
func TextStyle(level TextLevel) (size float32, weight int) {
	switch level {
	case TextTitle:
		return 28, 700
	case TextSection:
		return 15, 600
	case TextHeroNum:
		return 24, 700
	case TextNumber:
		return 20, 600
	case TextBody:
		return 14, 400
	case TextBodyStrong:
		return 14, 600
	case TextControl:
		return 14, 500
	case TextCaption:
		return 12, 400
	case TextMini:
		return 11, 500
	case TextTabBar:
		return 11, 500
	default:
		return 14, 400
	}
}

// Text creates a styled text element at level.
func Text(c *ui.Context, level TextLevel, s string) ui.Element {
	size, weight := TextStyle(level)
	return ui.Text(c, s).FontSize(size).FontWeight(weight).TextColor(Tokens(c).Text)
}

// Num creates a styled text element with tabular numerals so live updates don't jitter.
func Num(c *ui.Context, level TextLevel, s string) ui.Element {
	return Text(c, level, s).FontFeatures("tnum")
}

// Elevate applies the elevation shadow (or subtle top highlight in dark mode).
func Elevate(c *ui.Context, el ui.Element, level Elevation) ui.Element {
	k := Tokens(c)
	switch level {
	case ElevCard:
		if k.Dark {
			return el.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.045))
		}
		return el.Shadow(0, 1, 2, 0, ui.RGBA(24, 20, 16, 0.045)).
			Shadow(0, 6, 18, 0, ui.RGBA(24, 20, 16, 0.04))
	case ElevButton:
		if k.Dark {
			return el.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.06))
		}
		return el.Shadow(0, 1, 3, 0, ui.RGBA(24, 20, 16, 0.08))
	case ElevPopup:
		if k.Dark {
			return el.Border(1, ui.RGBA(255, 255, 255, 0.08)).
				Shadow(0, 14, 38, 0, ui.RGBA(0, 0, 0, 0.62))
		}
		return el.Shadow(0, 4, 14, 0, ui.RGBA(24, 20, 16, 0.12)).
			Shadow(0, 18, 42, 0, ui.RGBA(24, 20, 16, 0.20))
	default:
		return el
	}
}

// FmtCompactTokens formats a token count compactly (e.g., 34.5M, 128K, 420).
func FmtCompactTokens(n uint64) string {
	switch {
	case n >= 1_000_000_000:
		return fmt.Sprintf("%.2fB", float64(n)/1e9)
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 10_000:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	case n >= 1_000:
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	default:
		return fmt.Sprintf("%d", n)
	}
}

// FmtCost formats a cost string with currency symbol.
func FmtCost(usd float64, currency string, rates map[string]float64) string {
	rate := 1.0
	sym := "$"
	switch currency {
	case "CNY":
		if r, ok := rates["CNY"]; ok && r > 0 {
			rate = r
		} else {
			rate = 7.2
		}
		sym = "¥"
	case "EUR":
		if r, ok := rates["EUR"]; ok && r > 0 {
			rate = r
		} else {
			rate = 0.92
		}
		sym = "€"
	case "JPY":
		if r, ok := rates["JPY"]; ok && r > 0 {
			rate = r
		} else {
			rate = 152
		}
		sym = "¥"
	}
	v := usd * rate
	if currency == "JPY" {
		return fmt.Sprintf("%s%.0f", sym, v)
	}
	if v >= 100 {
		return fmt.Sprintf("%s%.1f", sym, v)
	}
	if v >= 1 {
		return fmt.Sprintf("%s%.2f", sym, v)
	}
	if v >= 0.01 {
		return fmt.Sprintf("%s%.3f", sym, v)
	}
	return fmt.Sprintf("%s%.4f", sym, v)
}
