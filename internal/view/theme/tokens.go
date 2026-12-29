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
	RadiusSm     float32 = 9
	RadiusFull   float32 = 999
	PagePad      float32 = 16
	CardGap      float32 = 12
	CardPad      float32 = 16
	ControlHigh  float32 = 44
	TouchMin     float32 = 44
	SheetTopRad  float32 = 28
	BottomBarH   float32 = 64
	BarIconSize  float32 = 21
	InlineIconSz float32 = 16
)

// TokenSet holds every color used by the UI.
type TokenSet struct {
	Dark bool

	Bg         ui.Color
	Card       ui.Color
	CardBorder ui.Color
	Track      ui.Color
	Hair       ui.Color
	Line       ui.Color
	GridLine   ui.Color
	Text       ui.Color
	Muted      ui.Color
	Nav        ui.Color
	Selected   ui.Color
	Scrim      ui.Color
	Hover      ui.Color

	Accent     ui.Color
	AccentEnd  ui.Color
	OnAccent   ui.Color
	AccentText ui.Color
	AccentSoft ui.Color
	Focus      ui.Color
	Selection  ui.Color

	Ok       ui.Color
	OkEnd    ui.Color
	OkText   ui.Color
	OkSoft   ui.Color
	Warn     ui.Color
	WarnEnd  ui.Color
	WarnText ui.Color
	WarnSoft ui.Color
	Bad      ui.Color
	BadEnd   ui.Color
	BadText  ui.Color
	BadSoft  ui.Color

	QuotaOkLight   ui.Color
	QuotaOkDeep    ui.Color
	QuotaWarnLight ui.Color
	QuotaWarnDeep  ui.Color
	QuotaBadLight  ui.Color
	QuotaBadDeep   ui.Color

	ChartAlt       ui.Color
	ChartAltEnd    ui.Color
	ChartAltText   ui.Color
	ChartAltSoft   ui.Color
	ChartCache     ui.Color
	ChartCacheEnd  ui.Color
	ChartCacheText ui.Color
	ChartCacheSoft ui.Color
	PaceTick       ui.Color
	PaceHalo       ui.Color
	IconLightBg    ui.Color
	IconDarkInk    ui.Color

	Toast   ui.Color
	OnToast ui.Color
}

var lightTokens = TokenSet{
	Dark: false,

	Bg:         ui.Hex("#F7F6F3"),
	Card:       ui.Hex("#FFFFFF"),
	CardBorder: ui.Hex("#E7E3DC"),
	Track:      ui.Hex("#EFECE6"),
	Hair:       ui.Hex("#EAE6DF"),
	Line:       ui.Hex("#D8D3C9"),
	GridLine:   ui.RGBA(24, 24, 27, 0.07),
	Text:       ui.Hex("#18181B"),
	Muted:      ui.Hex("#5F5C56"),
	Nav:        ui.Hex("#4A4742"),
	Selected:   ui.Hex("#E5E0D7"),
	Scrim:      ui.RGBA(18, 17, 15, 0.38),
	Hover:      ui.RGBA(24, 24, 27, 0.045),

	Accent:     ui.Hex("#BF4A20"),
	AccentEnd:  ui.Hex("#DC6437"),
	OnAccent:   ui.Hex("#FFFFFF"),
	AccentText: ui.Hex("#9E3915"),
	AccentSoft: ui.Hex("#FDF0EA"),
	Focus:      ui.Hex("#9E3915"),
	Selection:  ui.RGBA(191, 74, 32, 0.20),

	Ok:       ui.Hex("#1D8A56"),
	OkEnd:    ui.Hex("#2CA86D"),
	OkText:   ui.Hex("#13683E"),
	OkSoft:   ui.Hex("#E7F6EE"),
	Warn:     ui.Hex("#C87812"),
	WarnEnd:  ui.Hex("#E3962B"),
	WarnText: ui.Hex("#864D06"),
	WarnSoft: ui.Hex("#FCF1DF"),
	Bad:      ui.Hex("#C93632"),
	BadEnd:   ui.Hex("#E25550"),
	BadText:  ui.Hex("#9E211E"),
	BadSoft:  ui.Hex("#FDECEB"),

	QuotaOkLight:   ui.Hex("#6EE2A3"),
	QuotaOkDeep:    ui.Hex("#167D4D"),
	QuotaWarnLight: ui.Hex("#FAD26A"),
	QuotaWarnDeep:  ui.Hex("#C46D0E"),
	QuotaBadLight:  ui.Hex("#F8928C"),
	QuotaBadDeep:   ui.Hex("#BF2824"),

	ChartAlt:       ui.Hex("#1E7A8A"),
	ChartAltEnd:    ui.Hex("#2F9CAE"),
	ChartAltText:   ui.Hex("#146370"),
	ChartAltSoft:   ui.Hex("#E6F4F6"),
	ChartCache:     ui.Hex("#5658A8"),
	ChartCacheEnd:  ui.Hex("#7375C7"),
	ChartCacheText: ui.Hex("#45478F"),
	ChartCacheSoft: ui.Hex("#ECECFA"),
	PaceTick:       ui.Hex("#18181B"),
	PaceHalo:       ui.RGBA(255, 255, 255, 0.92),
	IconLightBg:    ui.Hex("#FFFFFF"),
	IconDarkInk:    ui.Hex("#18181B"),

	Toast:   ui.Hex("#1E1D1B"),
	OnToast: ui.Hex("#FFFFFF"),
}

var darkTokens = TokenSet{
	Dark: true,

	Bg:         ui.Hex("#0D0E12"),
	Card:       ui.Hex("#16181E"),
	CardBorder: ui.Hex("#252832"),
	Track:      ui.Hex("#21242C"),
	Hair:       ui.Hex("#242730"),
	Line:       ui.Hex("#333744"),
	GridLine:   ui.RGBA(244, 243, 239, 0.08),
	Text:       ui.Hex("#F4F3EF"),
	Muted:      ui.Hex("#9D9A92"),
	Nav:        ui.Hex("#C7C4BC"),
	Selected:   ui.Hex("#2B2F3A"),
	Scrim:      ui.RGBA(0, 0, 0, 0.64),
	Hover:      ui.RGBA(255, 255, 255, 0.045),

	Accent:     ui.Hex("#EA774E"),
	AccentEnd:  ui.Hex("#F5986E"),
	OnAccent:   ui.Hex("#161210"),
	AccentText: ui.Hex("#F7A181"),
	AccentSoft: ui.Hex("#2E1E19"),
	Focus:      ui.Hex("#F7A181"),
	Selection:  ui.RGBA(234, 119, 78, 0.32),

	Ok:       ui.Hex("#39C87E"),
	OkEnd:    ui.Hex("#62DB9C"),
	OkText:   ui.Hex("#7CE5AC"),
	OkSoft:   ui.Hex("#152D22"),
	Warn:     ui.Hex("#F2A93B"),
	WarnEnd:  ui.Hex("#F7C26B"),
	WarnText: ui.Hex("#F7C77C"),
	WarnSoft: ui.Hex("#2F2516"),
	Bad:      ui.Hex("#F26661"),
	BadEnd:   ui.Hex("#F78B87"),
	BadText:  ui.Hex("#F9A19D"),
	BadSoft:  ui.Hex("#341C1D"),

	QuotaOkLight:   ui.Hex("#8CF0B8"),
	QuotaOkDeep:    ui.Hex("#1F9B5E"),
	QuotaWarnLight: ui.Hex("#FFE082"),
	QuotaWarnDeep:  ui.Hex("#D87F16"),
	QuotaBadLight:  ui.Hex("#FFA6A1"),
	QuotaBadDeep:   ui.Hex("#D63834"),

	ChartAlt:       ui.Hex("#4CC0D0"),
	ChartAltEnd:    ui.Hex("#77D5E2"),
	ChartAltText:   ui.Hex("#6ED5E3"),
	ChartAltSoft:   ui.Hex("#152A30"),
	ChartCache:     ui.Hex("#9296E8"),
	ChartCacheEnd:  ui.Hex("#B0B3F2"),
	ChartCacheText: ui.Hex("#A8ACF2"),
	ChartCacheSoft: ui.Hex("#1F2036"),
	PaceTick:       ui.Hex("#F4F3EF"),
	PaceHalo:       ui.RGBA(22, 24, 30, 0.92),
	IconLightBg:    ui.Hex("#F4F3EF"),
	IconDarkInk:    ui.Hex("#18181B"),

	Toast:   ui.Hex("#2E313A"),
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
		return 24, 700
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
		el.Border(1, k.CardBorder)
		if k.Dark {
			return el.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.05)).
				Shadow(0, 8, 20, -4, ui.RGBA(0, 0, 0, 0.42))
		}
		return el.Shadow(0, 1, 2, 0, ui.RGBA(24, 20, 16, 0.04)).
			Shadow(0, 8, 22, -4, ui.RGBA(24, 20, 16, 0.055))
	case ElevButton:
		if k.Dark {
			return el.InsetShadow(0, 1, 0, 0, ui.RGBA(255, 255, 255, 0.07)).
				Shadow(0, 2, 6, 0, ui.RGBA(0, 0, 0, 0.35))
		}
		return el.Shadow(0, 1, 3, 0, ui.RGBA(24, 20, 16, 0.08))
	case ElevPopup:
		el.Border(1, k.CardBorder)
		if k.Dark {
			return el.Shadow(0, 16, 40, 0, ui.RGBA(0, 0, 0, 0.66))
		}
		return el.Shadow(0, 4, 14, 0, ui.RGBA(24, 20, 16, 0.10)).
			Shadow(0, 20, 44, -4, ui.RGBA(24, 20, 16, 0.18))
	default:
		return el
	}
}

// ElevateBottomBar applies a crisp top hairline and upward lift shadow to the bottom navigation bar.
func ElevateBottomBar(c *ui.Context, el ui.Element) ui.Element {
	k := Tokens(c)
	if k.Dark {
		return el.InsetShadow(0, 1, 0, 0, k.CardBorder).
			Shadow(0, -6, 18, 0, ui.RGBA(0, 0, 0, 0.36))
	}
	return el.InsetShadow(0, 1, 0, 0, k.Hair).
		Shadow(0, -4, 16, 0, ui.RGBA(24, 20, 16, 0.045))
}

// FocusGlow adds a soft accent outer halo around an active input cell (e.g., PIN digit box).
func FocusGlow(c *ui.Context, el ui.Element) ui.Element {
	k := Tokens(c)
	return el.Shadow(0, 0, 0, 3, k.Selection)
}

// LinearGrad builds an Oklab-interpolated linear gradient so midpoints stay vibrant.
func LinearGrad(from, to ui.Color, angle float32) ui.LinearGradient {
	return ui.LinearGradient{
		From:  from,
		To:    to,
		Angle: angle,
		Oklab: true,
	}
}

// QuotaMeterStyle returns a left-light to right-deep Oklab gradient and accessible
// percentage text color that smoothly transitions from green -> yellow -> red
// based on consumption (usedPct in 0..100).
func QuotaMeterStyle(k *TokenSet, usedPct float64, warn, exhausted bool) (ui.LinearGradient, ui.Color) {
	u := usedPct / 100.0
	if u < 0 {
		u = 0
	}
	if u > 1 {
		u = 1
	}
	if exhausted {
		u = 1.0
	} else if warn && u < 0.80 {
		u = 0.80
	}

	var left, right, textCol ui.Color
	switch {
	case u <= 0.15:
		left, right, textCol = k.QuotaOkLight, k.QuotaOkDeep, k.OkText
	case u <= 0.55:
		t := float32((u - 0.15) / 0.40)
		left = k.QuotaOkLight.MixOklab(k.QuotaWarnLight, t)
		right = k.QuotaOkDeep.MixOklab(k.QuotaWarnDeep, t)
		textCol = k.OkText.MixOklab(k.WarnText, t)
	case u <= 0.85:
		t := float32((u - 0.55) / 0.30)
		left = k.QuotaWarnLight.MixOklab(k.QuotaBadLight, t)
		right = k.QuotaWarnDeep.MixOklab(k.QuotaBadDeep, t)
		textCol = k.WarnText.MixOklab(k.BadText, t)
	default:
		left, right, textCol = k.QuotaBadLight, k.QuotaBadDeep, k.BadText
	}

	grad := ui.LinearGradient{
		From:  left,
		To:    right,
		Angle: 90,
		Oklab: true,
		Stops: []ui.GradientStop{
			{Color: left, At: 0},
			{Color: left.MixOklab(right, 0.46), At: 0.5},
			{Color: right, At: 1},
		},
	}
	return grad, textCol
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
