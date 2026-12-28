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
