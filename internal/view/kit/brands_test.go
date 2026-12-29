package kit

import (
	"testing"

	"ccswitch-mobile/internal/model"
)

func TestBrandIconsCatalog(t *testing.T) {
	if len(brandRegistry) < 40 {
		t.Fatalf("expected >= 40 brand icons registered, got %d", len(brandRegistry))
	}

	// Verify every SVG parses with positive bounds and zero unsupported features (no <filter>, <pattern>, <image>).
	for name, spec := range brandRegistry {
		if spec.SVG != nil {
			w, h := spec.SVG.Size()
			if w <= 0 || h <= 0 {
				t.Errorf("svg %q has invalid size %vx%v", name, w, h)
			}
			if unsup := spec.SVG.Unsupported(); len(unsup) > 0 {
				t.Errorf("svg %q has unsupported features: %v", name, unsup)
			}
		} else if spec.Bitmap != nil {
			w, h := spec.Bitmap.Size()
			if w <= 0 || h <= 0 {
				t.Errorf("bitmap %q has invalid size %dx%d", name, w, h)
			}
		} else {
			t.Errorf("brand %q has neither SVG nor Bitmap", name)
		}
	}

	// All 11 cc-switch Auth Center targets must resolve to registered icons.
	authTargets := []string{
		"claude_official", "github_copilot", "codex_oauth", "xai_oauth",
		"kimi_oauth", "dsh_account", "agy_oauth", "workbuddy_account",
		"codebuddy_oauth", "qoder_oauth", "stepcode_oauth",
	}
	for _, tgt := range authTargets {
		icon := ResolveAuthSectionIcon(model.AuthSection{Target: tgt})
		if _, ok := lookupBrand(icon); !ok {
			t.Errorf("auth target %q resolved to missing brand icon %q", tgt, icon)
		}
	}

	// All 20 cc-switch AppIds must resolve to registered icons.
	appIDs := []string{
		"claude", "claude-desktop", "codex", "gemini", "grokbuild",
		"opencode", "openclaw", "hermes", "pi", "mcode",
		"kimi", "dsh", "qoder", "agy", "omp",
		"copilot", "workbuddy", "codebuddy", "zcode", "stepcode",
	}
	for _, app := range appIDs {
		icon := ResolveAppIcon(app)
		if _, ok := lookupBrand(icon); !ok {
			t.Errorf("app id %q resolved to missing brand icon %q", app, icon)
		}
		if label := DisplayAppName(app); label == "" {
			t.Errorf("app id %q has empty display name", app)
		}
	}

	// Provider and model keyword matching sanity checks.
	if got := ResolveProviderIcon("Claude Official", "claude"); got != "claude" {
		t.Errorf("expected claude, got %q", got)
	}
	if got := ResolveProviderIcon("OpenAI Pro", "codex"); got != "openai" {
		t.Errorf("expected openai, got %q", got)
	}
	if got := ResolveProviderIcon("Antigravity Ultra", "agy"); got != "antigravity" {
		t.Errorf("expected antigravity, got %q", got)
	}
	if got := ResolveModelIcon("claude-sonnet-4-5"); got != "claude" {
		t.Errorf("expected claude, got %q", got)
	}
	if got := ResolveModelIcon("gpt-5.2-codex"); got != "openai" {
		t.Errorf("expected openai, got %q", got)
	}
	if got := ResolveModelIcon("gemini-3-pro"); got != "gemini" {
		t.Errorf("expected gemini, got %q", got)
	}
}

func TestCoreActionIconsDistinct(t *testing.T) {
	if IconSVG("widget") == nil {
		t.Fatal("missing widget icon")
	}
	if IconSVG("apps") == nil {
		t.Fatal("missing apps icon")
	}
	if IconSVG("theme-auto") == nil {
		t.Fatal("missing theme-auto icon")
	}
	if IconSVG("widget") == IconSVG("apps") {
		t.Fatal("expected widget and apps icons to be distinct")
	}
	for name, svg := range icons {
		if svg == nil {
			t.Errorf("icon %q is nil", name)
			continue
		}
		if unsup := svg.Unsupported(); len(unsup) > 0 {
			t.Errorf("icon %q has unsupported features: %v", name, unsup)
		}
	}
}
