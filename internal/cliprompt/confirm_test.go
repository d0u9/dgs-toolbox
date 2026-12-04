package cliprompt

import (
	"bytes"
	"strings"
	"testing"
)

func TestConfirm(t *testing.T) {
	for input, want := range map[string]bool{" Y\n": true, "yes": true, "no\n": false, "\n": false, "": false} {
		var out bytes.Buffer
		if got := Confirm(strings.NewReader(input), &out, "Proceed? [y/N] "); got != want || out.String() != "Proceed? [y/N] " {
			t.Errorf("%q: got %t with prompt %q", input, got, out.String())
		}
	}
}
