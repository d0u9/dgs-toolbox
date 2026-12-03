package homepath

import (
	"path/filepath"
	"testing"
)

func TestExpand(t *testing.T) {
	home := t.TempDir()
	for input, want := range map[string]string{
		"~": home, "~/papers": filepath.Join(home, "papers"), "~/a/../b": filepath.Join(home, "b"),
		"~alice/papers": "~alice/papers", `~\album`: `~\album`, "papers": "papers", "": "",
	} {
		if got := Expand(input, home); got != want {
			t.Errorf("Expand(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestUserUsesHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got := User("~/notes"); got != filepath.Join(home, "notes") {
		t.Fatalf("User = %q", got)
	}
}

func TestKeepSuffixDoesNotClean(t *testing.T) {
	if got, ok := ExpandWith("~/a//b", "/home/alice", KeepSuffix); !ok || got != "/home/alice/a//b" {
		t.Fatalf("ExpandWith = %q, %t", got, ok)
	}
}
