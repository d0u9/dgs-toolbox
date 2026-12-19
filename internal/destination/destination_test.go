package destination

import (
	rcli "github.com/d0u9/rhumb/cli"
	"testing"
)

func TestResolve(t *testing.T) {
	for _, s := range []string{"out", "./host-a:out", "dir/file:name", "/tmp/out"} {
		if d, err := Resolve(s); err != nil || d != rcli.LocalTarget(s) {
			t.Fatalf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"host-a:out", "alice@host-a:~/out", "host-a:/srv/demo/"} {
		d, err := Resolve(s)
		if _, ok := d.(ssh); err != nil || !ok {
			t.Fatalf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"", "-oProxyCommand=bad:x", "host-a:../etc", "host-a:", "other://host-a/out", "host-a:a\nb"} {
		if _, err := Resolve(s); err == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
