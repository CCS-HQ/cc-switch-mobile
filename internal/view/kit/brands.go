package kit

import (
	_ "embed"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/i18n"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/theme"
)

//go:embed brand_assets/hermes.png
var hermesPNG []byte

//go:embed brand_assets/zcode.png
var zcodePNG []byte

// BrandSpec holds a parsed cc-switch brand/app icon and its box-rendering hints.
type BrandSpec struct {
	Name         string
	SVG          *ui.SVG
	Bitmap       *ui.Bitmap
	Tile         bool // Icon includes its own solid rounded background square.
	LightBacking bool // Contains near-black ink strokes that need a light pill in dark mode.
}

var brandRegistry = map[string]BrandSpec{}

func init() {
	tileIcons := map[string]bool{
		"omp":       true,
		"workbuddy": true,
		"zcode":     true,
	}
	lightBackingIcons := map[string]bool{
		"opencode": true,
		"hermes":   true,
	}
	for name, raw := range brandSVGRaw {
		svg, err := ui.ParseSVG([]byte(raw))
		if err != nil {
			panic("kit: failed to parse brand svg " + name + ": " + err.Error())
		}
		brandRegistry[name] = BrandSpec{
			Name:         name,
			SVG:          svg,
			Tile:         tileIcons[name],
			LightBacking: lightBackingIcons[name],
		}
	}
	if bmp, err := ui.DecodeBitmap(hermesPNG); err == nil {
		brandRegistry["hermes"] = BrandSpec{
			Name:         "hermes",
			Bitmap:       bmp,
			LightBacking: true,
		}
	} else {
		panic("kit: failed to decode hermes.png: " + err.Error())
	}
	if bmp, err := ui.DecodeBitmap(zcodePNG); err == nil {
		brandRegistry["zcode"] = BrandSpec{
			Name:   "zcode",
			Bitmap: bmp,
			Tile:   true,
		}
	} else {
		panic("kit: failed to decode zcode.png: " + err.Error())
	}
}

func lookupBrand(key string) (BrandSpec, bool) {
	k := strings.ToLower(strings.TrimSpace(key))
	if k == "" {
		return BrandSpec{}, false
	}
	if spec, ok := brandRegistry[k]; ok {
		return spec, true
	}
	return BrandSpec{}, false
}

// App ID -> canonical cc-switch icon key (mirrors src/components/shell/AppGlyph.tsx).
var appIconMap = map[string]string{
	"claude":         "claude",
	"claude-desktop": "claude",
	"codex":          "openai",
	"gemini":         "gemini",
	"grokbuild":      "grok",
	"opencode":       "opencode",
	"openclaw":       "openclaw",
	"claw":           "openclaw",
	"hermes":         "hermes",
	"pi":             "pi",
	"mcode":          "minimax",
	"kimi":           "kimi",
	"dsh":            "deepseek",
	"qoder":          "qoder",
	"agy":            "antigravity",
	"antigravity":    "antigravity",
	"omp":            "omp",
	"copilot":        "githubcopilot",
	"githubcopilot":  "githubcopilot",
	"workbuddy":      "workbuddy",
	"codebuddy":      "codebuddy",
	"zcode":          "zcode",
	"stepcode":       "stepfun",
	"chatgpt":        "openai",
	"openai":         "openai",
}

// Auth Center target -> canonical cc-switch icon key (mirrors routes_auth.rs & authSectionOrder.ts).
var authTargetIconMap = map[string]string{
	"claude_official":   "claude",
	"github_copilot":    "githubcopilot",
	"codex_oauth":       "openai",
	"xai_oauth":         "xai",
	"kimi_oauth":        "kimi",
	"dsh_account":       "deepseek",
	"agy_oauth":         "antigravity",
	"workbuddy_account": "workbuddy",
	"codebuddy_oauth":   "codebuddy",
	"qoder_oauth":       "qoder",
	"stepcode_oauth":    "stepfun",
}

// DisplayAppName returns the concise display name for any cc-switch AppId.
func DisplayAppName(appType string) string {
	switch strings.ToLower(strings.TrimSpace(appType)) {
	case "", "all":
		return i18n.T("全部")
	case "claude":
		return "Claude"
	case "claude-desktop":
		return "Claude Desk"
	case "codex":
		return "Codex"
	case "gemini":
		return "Gemini"
	case "grokbuild":
		return "Grok"
	case "opencode":
		return "OpenCode"
	case "openclaw":
		return "OpenClaw"
	case "hermes":
		return "Hermes"
	case "pi":
		return "Pi"
	case "mcode":
		return "MiniMax"
	case "kimi":
		return "Kimi"
	case "dsh":
		return "DSH"
	case "qoder":
		return "Qoder"
	case "agy":
		return "Antigravity"
	case "omp":
		return "Oh My Pi"
	case "copilot":
		return "Copilot"
	case "workbuddy":
		return "WorkBuddy"
	case "codebuddy":
		return "CodeBuddy"
	case "zcode":
		return "ZCode"
	case "stepcode":
		return "Step Code"
	default:
		return appType
	}
}

// ResolveAppIcon returns the canonical brand icon key for an AppId.
func ResolveAppIcon(appType string) string {
	k := strings.ToLower(strings.TrimSpace(appType))
	if icon, ok := appIconMap[k]; ok {
		return icon
	}
	if _, ok := lookupBrand(k); ok {
		return k
	}
	return ""
}

// ResolveAuthSectionIcon resolves the cc-switch icon key for an Auth Center section.
func ResolveAuthSectionIcon(sec model.AuthSection) string {
	icon := strings.ToLower(strings.TrimSpace(sec.Icon))
	if _, ok := lookupBrand(icon); ok {
		return icon
	}
	target := strings.ToLower(strings.TrimSpace(sec.Target))
	if mapped, ok := authTargetIconMap[target]; ok {
		return mapped
	}
	return ResolveProviderIcon(sec.Name, "")
}

type keywordRule struct {
	icon     string
	keywords []string
}

var providerKeywordRules = []keywordRule{
	{"claude", []string{"claude"}},
	{"anthropic", []string{"anthropic"}},
	{"githubcopilot", []string{"github copilot", "githubcopilot", "copilot"}},
	{"antigravity", []string{"antigravity", "agy"}},
	{"openai", []string{"openai", "chatgpt", "codex"}},
	{"gemini", []string{"gemini"}},
	{"google", []string{"google", "vertex"}},
	{"deepseek", []string{"deepseek", "dsh"}},
	{"openrouter", []string{"openrouter"}},
	{"xai", []string{"xai", "x.ai"}},
	{"grok", []string{"grok"}},
	{"kimi", []string{"kimi", "moonshot"}},
	{"minimax", []string{"minimax", "mcode"}},
	{"qwen", []string{"qwen", "tongyi", "bailian", "dashscope"}},
	{"alibaba", []string{"alibaba", "aliyun"}},
	{"zcode", []string{"zcode"}},
	{"zhipu", []string{"zhipu", "glm", "bigmodel", "chatglm"}},
	{"siliconflow", []string{"siliconflow", "silicon", "硅基"}},
	{"mistral", []string{"mistral"}},
	{"ollama", []string{"ollama"}},
	{"doubao", []string{"doubao", "volc", "ark", "火山"}},
	{"bytedance", []string{"bytedance", "byteplus"}},
	{"hunyuan", []string{"hunyuan", "混元"}},
	{"baidu", []string{"baidu", "wenxin", "ernie"}},
	{"aws", []string{"aws", "bedrock", "amazon"}},
	{"azure", []string{"azure"}},
	{"cloudflare", []string{"cloudflare"}},
	{"perplexity", []string{"perplexity"}},
	{"meta", []string{"meta", "llama"}},
	{"nvidia", []string{"nvidia"}},
	{"vercel", []string{"vercel"}},
	{"qoder", []string{"qoder"}},
	{"opencode", []string{"opencode"}},
	{"openclaw", []string{"openclaw"}},
	{"workbuddy", []string{"workbuddy"}},
	{"codebuddy", []string{"codebuddy"}},
	{"stepfun", []string{"stepfun", "stepcode", "step code", "阶跃"}},
	{"hermes", []string{"hermes", "nous"}},
	{"omp", []string{"oh my pi", "oh-my-pi", "omp"}},
}

// ResolveProviderIcon resolves a provider name (falling back to appType) to a brand icon key.
func ResolveProviderIcon(providerName, appType string) string {
	lower := strings.ToLower(strings.TrimSpace(providerName))
	if lower != "" {
		for _, rule := range providerKeywordRules {
			for _, kw := range rule.keywords {
				if strings.Contains(lower, kw) {
					return rule.icon
				}
			}
		}
	}
	return ResolveAppIcon(appType)
}

var modelKeywordRules = []keywordRule{
	{"claude", []string{"claude"}},
	{"openai", []string{"gpt-", "gpt4", "gpt5", "o1-", "o3-", "o4-", "codex", "chatgpt"}},
	{"gemini", []string{"gemini", "gemma"}},
	{"deepseek", []string{"deepseek"}},
	{"grok", []string{"grok"}},
	{"kimi", []string{"kimi", "moonshot"}},
	{"minimax", []string{"minimax", "abab"}},
	{"qwen", []string{"qwen", "qwq"}},
	{"zhipu", []string{"glm", "chatglm"}},
	{"mistral", []string{"mistral", "mixtral", "codestral"}},
	{"doubao", []string{"doubao"}},
	{"hunyuan", []string{"hunyuan"}},
	{"baidu", []string{"ernie"}},
	{"meta", []string{"llama"}},
	{"stepfun", []string{"step-"}},
	{"hermes", []string{"hermes"}},
}

// ResolveModelIcon resolves a model ID/name to its owning brand icon key.
func ResolveModelIcon(modelName string) string {
	lower := strings.ToLower(strings.TrimSpace(modelName))
	if lower == "" {
		return ""
	}
	for _, rule := range modelKeywordRules {
		for _, kw := range rule.keywords {
			if strings.Contains(lower, kw) {
				return rule.icon
			}
		}
	}
	return ""
}

func brandInitials(name string) string {
	words := strings.Fields(strings.TrimSpace(name))
	var out []rune
	for _, w := range words {
		r := []rune(w)
		if len(r) > 0 {
			out = append(out, r[0])
		}
		if len(out) >= 2 {
			break
		}
	}
	if len(out) == 0 {
		return "AI"
	}
	return strings.ToUpper(string(out))
}

func brandSource(spec BrandSpec) ui.ImageSource {
	if spec.SVG != nil {
		return spec.SVG
	}
	return spec.Bitmap
}

// BrandIconBox renders a rounded square icon box aligned with cc-switch's ProviderIconBox.
// Tile icons fill the rounded frame; transparent icons are centered at ~64% scale with a light
// backing pad in dark mode when the artwork uses fixed near-black ink.
func BrandIconBox(c *ui.Context, iconKey, fallbackName string, boxSize, radius float32) ui.Element {
	k := theme.Tokens(c)
	spec, ok := lookupBrand(iconKey)
	if !ok {
		return ui.Box(c).
			Size(boxSize, boxSize).
			Radius(radius).
			Background(k.Track).
			Border(1, k.Hair).
			Center().
			Shrink(0).
			Children(func() {
				theme.Text(c, theme.TextMini, brandInitials(fallbackName)).
					TextColor(k.Muted).
					FontWeight(700).
					SingleLine()
			})
	}
	if spec.Tile {
		return ui.Box(c).
			Size(boxSize, boxSize).
			Radius(radius).
			Clip().
			Border(1, k.CardBorder).
			Shrink(0).
			Children(func() {
				ui.Image(c, brandSource(spec)).Size(boxSize, boxSize).Fit(ui.Cover)
			})
	}
	bg, border, ink := k.Track, k.Hair, k.Text
	if k.Dark && spec.LightBacking {
		bg, border, ink = k.IconLightBg, k.CardBorder, k.IconDarkInk
	}
	glyph := float32(math.Round(float64(boxSize * 0.64)))
	return ui.Box(c).
		Size(boxSize, boxSize).
		Radius(radius).
		Background(bg).
		Border(1, border).
		TextColor(ink).
		Center().
		Shrink(0).
		Children(func() {
			ui.Image(c, brandSource(spec)).Size(glyph, glyph).Fit(ui.Contain)
		})
}

// AppGlyph renders a compact inline app brand icon for filter chips, metric captions, and log rows.
func AppGlyph(c *ui.Context, appType string, size float32) ui.Element {
	k := theme.Tokens(c)
	lower := strings.ToLower(strings.TrimSpace(appType))
	if lower == "" || lower == "all" {
		return ui.Icon(c, IconSVG("widget")).Size(size, size).Shrink(0)
	}
	iconKey := ResolveAppIcon(lower)
	spec, ok := lookupBrand(iconKey)
	if !ok {
		return ui.Icon(c, IconSVG("spark")).Size(size, size).Shrink(0)
	}
	if spec.Tile {
		return ui.Box(c).
			Size(size, size).
			Radius(size * 0.25).
			Clip().
			Shrink(0).
			Children(func() {
				ui.Image(c, brandSource(spec)).Size(size, size).Fit(ui.Cover)
			})
	}
	if k.Dark && spec.LightBacking {
		return ui.Box(c).
			Size(size+4, size+4).
			Radius(5).
			Background(k.IconLightBg).
			TextColor(k.IconDarkInk).
			Center().
			Shrink(0).
			Children(func() {
				ui.Image(c, brandSource(spec)).Size(size, size).Fit(ui.Contain)
			})
	}
	box := ui.Box(c).
		Size(size, size).
		Center().
		Shrink(0).
		TextColor(k.Text)
	box.Children(func() {
		ui.Image(c, brandSource(spec)).Size(size, size).Fit(ui.Contain)
		// Subtle desktop dot distinguishes Claude Desktop from Claude Code CLI (mirrors AppGlyph.tsx).
		if lower == "claude-desktop" {
			dotSz := float32(math.Max(5, math.Round(float64(size*0.36))))
			ui.Box(c).
				Absolute().
				Right(-1).
				Bottom(-1).
				Size(dotSz, dotSz).
				Radius(theme.RadiusFull).
				Background(k.ChartAlt).
				Border(1, k.Card)
		}
	})
	return box
}
