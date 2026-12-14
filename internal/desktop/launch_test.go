package desktop

import "testing"

func TestMissingDesktopLauncher(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, launch := range []func(string) error{Open, QuickLook, Reveal} {
		if err := launch("example file"); err == nil {
			t.Fatal("missing desktop launcher must fail at startup")
		}
	}
}
