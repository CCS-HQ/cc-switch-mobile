package theme

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Shared motion curves and springs (single source of truth).
var (
	SpringSnappy = ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.12},
		Oklab:  true,
	}
	SpringSmooth = ui.Animation{
		Spring: ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0},
		Oklab:  true,
	}
	FastColor = ui.Animation{
		Duration: 180 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	NumericRoll = ui.ContentTransition{
		Numeric:   true,
		Animation: &SpringSmooth,
	}
)

// PageStageTransition returns a directional slide+fade transition for top-level tab switches.
func PageStageTransition(dir float32) ui.ElementTransition {
	return ui.ElementTransition{
		Colors:       true,
		Duration:     220 * time.Millisecond,
		Ease:         ui.EaseOut,
		Enter:        &ui.Motion{X: 20 * dir, Opacity: 0},
		ExitDuration: 150 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Exit:         &ui.Motion{X: -20 * dir, Opacity: 0},
	}
}

// SubTabTransition fades and lifts content slightly when switching sub-tabs or widget previews.
func SubTabTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Colors:       true,
		Duration:     180 * time.Millisecond,
		Ease:         ui.EaseOut,
		Enter:        &ui.Motion{Y: 8, Opacity: 0},
		ExitDuration: 120 * time.Millisecond,
		Exit:         &ui.Motion{Opacity: 0},
	}
}

// SheetScrimTransition fades bottom sheet backdrops in and out.
func SheetScrimTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Colors:       true,
		Duration:     200 * time.Millisecond,
		Ease:         ui.EaseOut,
		Enter:        &ui.Motion{Opacity: 0},
		ExitDuration: 150 * time.Millisecond,
		Exit:         &ui.Motion{Opacity: 0},
	}
}

// SheetPanelTransition slides bottom sheets up on open and down on close.
// Colors is set explicitly so dynamic height changes inside the sheet apply immediately.
func SheetPanelTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Colors:       true,
		Animation:    &SpringSmooth,
		Enter:        &ui.Motion{Y: 44, Opacity: 0},
		ExitDuration: 170 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Exit:         &ui.Motion{Y: 32, Opacity: 0},
	}
}

// ToastTransition springs toast pills in from below and gently retracts them on dismiss.
func ToastTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Colors:       true,
		Animation:    &SpringSnappy,
		Enter:        &ui.Motion{Y: 16, Scale: 0.94, Opacity: 0},
		ExitDuration: 150 * time.Millisecond,
		Exit:         &ui.Motion{Y: 10, Scale: 0.96, Opacity: 0},
	}
}

// PressScale applies a subtle spring scale-down while a control is pressed.
func PressScale(el ui.Element, pressed bool, minScale float32) ui.Element {
	target := float32(1)
	if pressed {
		target = minScale
	}
	s := el.AnimateTo("press", target, SpringSnappy)
	if s != 1 {
		el.Scale(s, s)
	}
	return el
}
