package theme

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func relLuminance(col ui.Color) float64 {
	lin := func(u uint8) float64 {
		c := float64(u) / 255.0
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(col.R) + 0.7152*lin(col.G) + 0.0722*lin(col.B)
}

func contrastRatio(a, b ui.Color) float64 {
	la, lb := relLuminance(a), relLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func TestContrast(t *testing.T) {
	for _, k := range []*TokenSet{&lightTokens, &darkTokens} {
		mode := "light"
		if k.Dark {
			mode = "dark"
		}
		pairs := []struct {
			name   string
			fg, bg ui.Color
			min    float64
		}{
			{"Text/Bg", k.Text, k.Bg, 4.5},
			{"Text/Card", k.Text, k.Card, 4.5},
			{"Text/Track", k.Text, k.Track, 4.5},
			{"Muted/Bg", k.Muted, k.Bg, 4.5},
			{"Muted/Card", k.Muted, k.Card, 4.5},
			{"Muted/Track", k.Muted, k.Track, 4.5},
			{"Nav/Card", k.Nav, k.Card, 4.5},
			{"AccentText/Card", k.AccentText, k.Card, 4.5},
			{"AccentText/AccentSoft", k.AccentText, k.AccentSoft, 4.5},
			{"OnAccent/Accent", k.OnAccent, k.Accent, 4.5},
			{"OkText/Card", k.OkText, k.Card, 4.5},
			{"OkText/OkSoft", k.OkText, k.OkSoft, 4.5},
			{"WarnText/Card", k.WarnText, k.Card, 4.5},
			{"WarnText/WarnSoft", k.WarnText, k.WarnSoft, 4.5},
			{"BadText/Card", k.BadText, k.Card, 4.5},
			{"BadText/BadSoft", k.BadText, k.BadSoft, 4.5},
			{"OnToast/Toast", k.OnToast, k.Toast, 4.5},
			{"ChartAltText/Card", k.ChartAltText, k.Card, 4.5},
			{"ChartAltText/ChartAltSoft", k.ChartAltText, k.ChartAltSoft, 4.5},
			{"ChartCacheText/Card", k.ChartCacheText, k.Card, 4.5},
			{"ChartCacheText/ChartCacheSoft", k.ChartCacheText, k.ChartCacheSoft, 4.5},
		}
		for _, p := range pairs {
			ratio := contrastRatio(p.fg, p.bg)
			if ratio < p.min {
				t.Errorf("%s %s contrast = %.2f < %.2f", mode, p.name, ratio, p.min)
			}
		}
	}
}

func TestQuotaMeterStyleGradientAndContrast(t *testing.T) {
	for _, k := range []*TokenSet{&lightTokens, &darkTokens} {
		mode := "light"
		if k.Dark {
			mode = "dark"
		}
		for pct := 0; pct <= 100; pct++ {
			grad, textCol := QuotaMeterStyle(k, float64(pct), pct >= 80, pct >= 100)
			if len(grad.Stops) != 3 {
				t.Fatalf("%s pct=%d: expected 3 gradient stops, got %d", mode, pct, len(grad.Stops))
			}
			left := grad.Stops[0].Color
			right := grad.Stops[len(grad.Stops)-1].Color
			if relLuminance(left) <= relLuminance(right) {
				t.Errorf("%s pct=%d: expected left-light right-deep, lum(left)=%.4f <= lum(right)=%.4f", mode, pct, relLuminance(left), relLuminance(right))
			}
			if ratio := contrastRatio(textCol, k.Card); ratio < 4.5 {
				t.Errorf("%s pct=%d: text contrast %.2f < 4.5", mode, pct, ratio)
			}
		}

		// Verify green -> yellow -> red progression.
		g0, _ := QuotaMeterStyle(k, 0, false, false)
		r0 := g0.Stops[2].Color
		if !(r0.G > r0.R && r0.G > r0.B) {
			t.Errorf("%s pct=0: expected green dominant, got RGB(%d,%d,%d)", mode, r0.R, r0.G, r0.B)
		}
		g55, _ := QuotaMeterStyle(k, 55, false, false)
		r55 := g55.Stops[2].Color
		if !(r55.R > r55.B && r55.G > r55.B) || r55 == r0 {
			t.Errorf("%s pct=55: expected yellow/amber distinct from green, got RGB(%d,%d,%d)", mode, r55.R, r55.G, r55.B)
		}
		g95, _ := QuotaMeterStyle(k, 95, true, false)
		r95 := g95.Stops[2].Color
		if !(r95.R > r95.G && r95.R > r95.B) {
			t.Errorf("%s pct=95: expected red dominant, got RGB(%d,%d,%d)", mode, r95.R, r95.G, r95.B)
		}
	}
}
