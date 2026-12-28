package tailnet

import "testing"

func TestSanitizeHostname(t *testing.T) {
	cases := map[string]string{
		"Pixel 9 Pro":       "pixel-9-pro",
		"  CC_Switch__Mob ": "cc-switch-mob",
		"---":               "cc-switch-mobile",
		"iPhone-16!":        "iphone-16",
	}
	for in, want := range cases {
		if got := sanitizeHostname(in); got != want {
			t.Fatalf("sanitizeHostname(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestManagerLifecycleDisabledByDefault(t *testing.T) {
	m := NewManager(t.TempDir(), nil)
	defer m.Close()
	if got := m.Status().Status; got != "disabled" {
		t.Fatalf("expected disabled status, got %q", got)
	}
}
