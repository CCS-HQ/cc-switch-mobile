package view

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app/fake"
	"ccswitch-mobile/internal/model"
	"ccswitch-mobile/internal/view/theme"
)

func TestDesignAllPackages(t *testing.T) {
	dirs := []string{
		".",
		"kit",
		"quotas",
		"usage",
		"devices",
	}
	for _, d := range dirs {
		theme.CheckDesign(t, d)
	}
}

func TestPhoneSnapshots(t *testing.T) {
	snapDir := os.Getenv("CCSWITCH_SNAP_DIR")
	cases := []struct {
		name string
		dark bool
		tab  Tab
		prep func(api *fake.Fake, s *Shell)
	}{
		{"quotas-light", false, TabQuotas, nil},
		{"quotas-dark", true, TabQuotas, nil},
		{"usage-light", false, TabUsage, nil},
		{"usage-dark", true, TabUsage, nil},
		{"usage-models-light", false, TabUsage, func(_ *fake.Fake, s *Shell) {
			s.UsagePage().SetBreakdownTab("models")
		}},
		{"usage-logs-dark", true, TabUsage, func(_ *fake.Fake, s *Shell) {
			s.UsagePage().SetBreakdownTab("logs")
		}},
		{"devices-light", false, TabDevices, nil},
		{"devices-dark", true, TabDevices, nil},
		{"widget-compact-light", false, TabUsage, func(_ *fake.Fake, s *Shell) {
			s.UsagePage().OpenWidgetStudio("compact")
		}},
		{"widget-wide-dark", true, TabUsage, func(_ *fake.Fake, s *Shell) {
			s.UsagePage().OpenWidgetStudio("wide")
		}},
		{"pin-sheet-light", false, TabDevices, func(_ *fake.Fake, s *Shell) {
			s.DevicesPage().OpenPINFor("Mac-Studio-Lab", []string{"192.168.1.105:15722"})
		}},
		{"empty-light", false, TabQuotas, func(api *fake.Fake, _ *Shell) {
			api.ClearPaired()
		}},
		{"offline-cache-dark", true, TabQuotas, func(api *fake.Fake, _ *Shell) {
			api.SetOffline()
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			api := fake.New()
			s := New(api)
			defer s.Close()
			s.SetForceDark(tc.dark)
			s.SetTab(tc.tab)
			if tc.prep != nil {
				tc.prep(api, s)
			}
			tt := ui.NewTester(s.View, 390, 844)
			tt.SetDark(tc.dark)
			tt.Frame()
			img := tt.Image()
			if img == nil || img.Bounds().Empty() {
				t.Fatalf("empty screenshot for %s", tc.name)
			}
			if snapDir != "" {
				if err := os.MkdirAll(snapDir, 0o755); err != nil {
					t.Fatal(err)
				}
				f, err := os.Create(filepath.Join(snapDir, tc.name+".png"))
				if err != nil {
					t.Fatal(err)
				}
				defer f.Close()
				if err := png.Encode(f, img); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestPinSheetDirectTyping(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabDevices)
	s.DevicesPage().OpenPINFor("Mac-Studio-Lab", []string{"192.168.1.105:15722"})

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	// There should be no extra placeholder text input below the 6 digit boxes.
	if tt.HasText("123456") {
		t.Fatal("unexpected separate 123456 placeholder input found in PIN sheet")
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("expected overlay PIN input to be auto-focused")
	}

	tt.Type("12a34567")
	tt.Frame()
	tt.Frame()

	texts := tt.Texts()
	for _, want := range []string{"1", "2", "3", "4", "5", "6"} {
		if !slices.Contains(texts, want) {
			t.Fatalf("expected digit %q rendered in boxes, texts=%v", want, texts)
		}
	}
	for _, forbid := range []string{"7", "a", "12a34567"} {
		if slices.Contains(texts, forbid) {
			t.Fatalf("expected %q filtered out, texts=%v", forbid, texts)
		}
	}
}

func TestWidgetStudioAndDeepLink(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabQuotas)

	// Deep link straight to usage tab.
	s.OpenPairingLink("ccswitch-mobile://open?tab=usage")
	if s.tab != TabUsage {
		t.Fatalf("expected TabUsage after deep link, got %v", s.tab)
	}

	// Open widget studio, toggle wide 4x2 and switch primary metric to Est. Cost.
	s.UsagePage().OpenWidgetStudio("compact")
	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	if err := tt.Click("概览 4×2"); err != nil {
		t.Fatalf("click wide segment: %v", err)
	}
	costSeg, ok := tt.AccessByRole(ui.RoleRadio, "预估费用")
	if !ok {
		t.Fatal("expected radio segment '预估费用' in widget studio sheet")
	}
	tt.ClickAt(costSeg.Bounds.X+costSeg.Bounds.W/2, costSeg.Bounds.Y+costSeg.Bounds.H/2)
	tt.Frame()

	if got := api.Settings().NormalizedWidget().Metric; got != "cost" {
		t.Fatalf("expected persisted widget metric 'cost', got %q", got)
	}
}

func TestMotionTransitions(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabQuotas)

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	// Switch tabs: Quotas -> Usage -> Devices and ensure transition animates & settles.
	if err := tt.Click("用量"); err != nil {
		t.Fatalf("click usage tab: %v", err)
	}
	if !tt.FramePending() {
		t.Fatal("expected pending animation frame after switching to usage tab")
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	if img := tt.Image(); img == nil || img.Bounds().Empty() {
		t.Fatal("empty image mid-transition to usage tab")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()

	// Click Est. Cost metric card and verify segmented/chart animations settle cleanly.
	if err := tt.Click("预估费用"); err != nil {
		t.Fatalf("click cost metric card: %v", err)
	}
	if !tt.FramePending() {
		t.Fatal("expected pending animation frame after selecting cost metric")
	}
	tt.Advance(900 * time.Millisecond)
	tt.Frame()

	// Switch to Devices tab.
	if err := tt.Click("设备"); err != nil {
		t.Fatalf("click devices tab: %v", err)
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()

	// Open and close the Widget Studio bottom sheet to verify overlay Enter/Exit transitions.
	s.SetTab(TabUsage)
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	s.UsagePage().OpenWidgetStudio("compact")
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("expected pending animation frame when opening widget studio sheet")
	}
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()

	s.UsagePage().CloseWidgetStudio()
	tt.Frame()
	tt.Advance(80 * time.Millisecond)
	tt.Frame()
	tt.Advance(900 * time.Millisecond)
	tt.Frame()
	if tt.HasText("统计周期") {
		t.Fatal("expected widget studio sheet to finish exiting and unmount")
	}
}

func TestUsageAllRangeAndHorizontalAppScroll(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabUsage)

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	// Top range Segmented must include "全部" (RangeAll).
	allRange, ok := tt.AccessByRole(ui.RoleRadio, "全部")
	if !ok {
		t.Fatal("expected '全部' radio option in Usage range selector")
	}
	tt.ClickAt(allRange.Bounds.X+allRange.Bounds.W/2, allRange.Bounds.Y+allRange.Bounds.H/2)
	tt.Frame()
	if rng, _ := s.UsagePage().CurrentFilter(); rng != model.RangeAll {
		t.Fatalf("expected RangeAll after clicking '全部' range option, got %q", rng)
	}

	// App filter rail must genuinely overflow horizontally on a 390dp phone screen.
	_, maxX := s.UsagePage().AppScrollX()
	if maxX <= 40 {
		t.Fatalf("expected horizontal app rail overflow (maxX > 40), got maxX=%v", maxX)
	}

	allChip, ok := tt.AccessByRole(ui.RoleButton, "全部")
	if !ok {
		t.Fatal("expected '全部' app chip button in Usage app rail")
	}
	y := allChip.Bounds.Y + allChip.Bounds.H/2

	// Horizontal touch swipe scrolls the app rail right.
	tt.FingerDown(320, y)
	tt.Advance(time.Millisecond)
	tt.FingerMove(120, y)
	tt.Frame()
	tt.FingerUp(120, y)
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	afterSwipe, _ := s.UsagePage().AppScrollX()
	if afterSwipe <= 100 {
		t.Fatalf("expected horizontal swipe to scroll app rail past 100, got X=%v (maxX=%v)", afterSwipe, maxX)
	}

	// Click OpenCode while scrolled to the right edge of the rail.
	if err := tt.Click("OpenCode"); err != nil {
		t.Fatalf("click OpenCode chip after scrolling: %v", err)
	}
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if _, appType := s.UsagePage().CurrentFilter(); appType != "opencode" {
		t.Fatalf("expected selected appType 'opencode', got %q", appType)
	}

	// Vertical mouse-wheel notches over the app rail map to horizontal scrolling (left then right).
	beforeWheelLeft, _ := s.UsagePage().AppScrollX()
	tt.Wheel(200, y, 0, -200)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	afterWheelLeft, _ := s.UsagePage().AppScrollX()
	if afterWheelLeft >= beforeWheelLeft {
		t.Fatalf("expected negative vertical wheel to scroll app rail left: before=%v after=%v", beforeWheelLeft, afterWheelLeft)
	}

	tt.Wheel(200, y, 0, 120)
	tt.Advance(250 * time.Millisecond)
	tt.Frame()
	afterWheelRight, _ := s.UsagePage().AppScrollX()
	if afterWheelRight <= afterWheelLeft {
		t.Fatalf("expected positive vertical wheel to scroll app rail right: before=%v after=%v", afterWheelLeft, afterWheelRight)
	}

	// Scroll back to the start with mouse wheel and select the "全部" app chip.
	tt.Wheel(200, y, 0, -1000)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	allChip, ok = tt.AccessByRole(ui.RoleButton, "全部")
	if !ok {
		t.Fatal("expected '全部' app chip after scrolling back")
	}
	tt.ClickAt(allChip.Bounds.X+allChip.Bounds.W/2, allChip.Bounds.Y+allChip.Bounds.H/2)
	tt.Frame()
	if _, appType := s.UsagePage().CurrentFilter(); appType != "all" {
		t.Fatalf("expected selected appType 'all', got %q", appType)
	}
}

func TestTailscaleCardAndSheet(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabDevices)

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	// Card renders "内置 Tailscale" cleanly without "远程连接与兜底" or "未启用".
	if !tt.HasText("内置 Tailscale") {
		t.Fatal("expected devices card to render '内置 Tailscale'")
	}
	if tt.HasText("远程连接与兜底") {
		t.Fatal("unexpected legacy title '远程连接与兜底' on devices card")
	}
	if tt.HasText("未启用") {
		t.Fatal("expected disabled badge '未启用' to be hidden on devices card")
	}

	// Open configuration sheet.
	if err := tt.Click("配置"); err != nil {
		t.Fatalf("click 配置: %v", err)
	}
	tt.Frame()
	if !tt.HasText("内置 Tailscale") || !tt.HasText("未启用") || !tt.HasText("启用") {
		t.Fatalf("expected sheet with '内置 Tailscale', '未启用', '启用', texts=%v", tt.Texts())
	}
	if tt.HasText("免配置 STUN 与 DHT 打洞默认开启，失败时回退至内置 Tailscale。") {
		t.Fatal("expected deleted description text not to appear in sheet")
	}
	if tt.HasText("内置 Tailscale 兜底") || tt.HasText("启用内置 Tailscale") {
		t.Fatal("unexpected legacy labels inside Tailscale sheet")
	}

	// Switch segmented control to "启用" and verify Auth Key field appears.
	enableSeg, ok := tt.AccessByRole(ui.RoleRadio, "启用")
	if !ok {
		t.Fatal("expected radio segment '启用' in Tailscale sheet")
	}
	tt.ClickAt(enableSeg.Bounds.X+enableSeg.Bounds.W/2, enableSeg.Bounds.Y+enableSeg.Bounds.H/2)
	tt.Frame()
	if !tt.HasText("Auth Key（可选，留空保留已保存密钥）") {
		t.Fatalf("expected Auth Key field after enabling Tailscale, texts=%v", tt.Texts())
	}
}

func TestAppearanceThreeModeCycleAcrossAllTabs(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetTab(TabQuotas)

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(true)
	tt.Frame()

	if got := s.Appearance(); got != "system" {
		t.Fatalf("expected default appearance 'system', got %q", got)
	}
	// Verify appearance button exists on TabQuotas and click: system -> light.
	btnQ, ok := tt.AccessByRole(ui.RoleButton, "外观")
	if !ok {
		t.Fatal("expected '外观' button in top-right header on TabQuotas")
	}
	tt.ClickAt(btnQ.Bounds.X+btnQ.Bounds.W/2, btnQ.Bounds.Y+btnQ.Bounds.H/2)
	tt.Frame()
	if got := s.Appearance(); got != "light" {
		t.Fatalf("expected 'light' after first click, got %q", got)
	}
	if got := api.Settings().Appearance; got != "light" {
		t.Fatalf("expected persisted appearance 'light', got %q", got)
	}
	if !tt.HasText("外观：日间") {
		t.Fatalf("expected toast '外观：日间', texts=%v", tt.Texts())
	}

	// Switch to TabUsage and click: light -> dark.
	s.SetTab(TabUsage)
	tt.Frame()
	btnU, ok := tt.AccessByRole(ui.RoleButton, "外观")
	if !ok {
		t.Fatal("expected '外观' button in top-right header on TabUsage")
	}
	tt.ClickAt(btnU.Bounds.X+btnU.Bounds.W/2, btnU.Bounds.Y+btnU.Bounds.H/2)
	tt.Frame()
	if got := s.Appearance(); got != "dark" {
		t.Fatalf("expected 'dark' after second click, got %q", got)
	}
	if got := api.Settings().Appearance; got != "dark" {
		t.Fatalf("expected persisted appearance 'dark', got %q", got)
	}
	if !tt.HasText("外观：夜间") {
		t.Fatalf("expected toast '外观：夜间', texts=%v", tt.Texts())
	}

	// Switch to TabDevices and click: dark -> system.
	s.SetTab(TabDevices)
	tt.Frame()
	btnD, ok := tt.AccessByRole(ui.RoleButton, "外观")
	if !ok {
		t.Fatal("expected '外观' button in top-right header on TabDevices")
	}
	tt.ClickAt(btnD.Bounds.X+btnD.Bounds.W/2, btnD.Bounds.Y+btnD.Bounds.H/2)
	tt.Frame()
	if got := s.Appearance(); got != "system" {
		t.Fatalf("expected 'system' after third click, got %q", got)
	}
	if got := api.Settings().Appearance; got != "system" {
		t.Fatalf("expected persisted appearance 'system', got %q", got)
	}
	if !tt.HasText("外观：跟随系统") {
		t.Fatalf("expected toast '外观：跟随系统', texts=%v", tt.Texts())
	}
}

func TestUsageSingleWidgetEntryAndResponsiveStudio(t *testing.T) {
	api := fake.New()
	s := New(api)
	defer s.Close()
	s.SetForceDark(false)
	s.SetTab(TabUsage)

	tt := ui.NewTester(s.View, 390, 844)
	tt.SetDark(false)
	tt.Frame()

	// Bottom duplicate widget entry must be removed.
	if tt.HasText("配置与预览") || tt.HasText("在手机主屏实时查看 Token、费用与 7 日趋势。") {
		t.Fatalf("expected duplicate bottom widget entry removed, texts=%v", tt.Texts())
	}

	// Top-bar widget button still opens the studio and supports all 4 responsive tiers.
	if err := tt.Click("桌面小组件"); err != nil {
		t.Fatalf("click top-bar widget button: %v", err)
	}
	tt.Frame()
	for _, label := range []string{"横条 4×1", "紧凑 2×2", "概览 4×2", "展开 4×3"} {
		seg, ok := tt.AccessByRole(ui.RoleRadio, label)
		if !ok {
			t.Fatalf("expected responsive preview tier radio %q", label)
		}
		tt.ClickAt(seg.Bounds.X+seg.Bounds.W/2, seg.Bounds.Y+seg.Bounds.H/2)
		tt.Frame()
	}
}
