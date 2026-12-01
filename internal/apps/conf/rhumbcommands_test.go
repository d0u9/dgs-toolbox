package conf

import (
	"slices"
	"testing"

	rcli "github.com/d0u9/rhumb/cli"
)

// runRhumbCommand finds commands by name at run time; a name rhumb does not
// register would fail only when a user reaches that action.
func TestRhumbCommandNamesExist(t *testing.T) {
	for _, name := range []string{"check", "targets", "export", "secret", "init", "reservations", "dns", "migrate"} {
		if !slices.ContainsFunc(rcli.Commands, func(c rcli.Command) bool { return c.Name == name }) {
			t.Errorf("rhumb registers no command %q", name)
		}
	}
}
