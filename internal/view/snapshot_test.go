package view

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"ccswitch-mobile/internal/app/fake"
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
