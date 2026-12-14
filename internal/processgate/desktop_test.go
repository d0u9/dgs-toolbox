package processgate

import (
	"reflect"
	"testing"
)

func TestCommands(t *testing.T) {
	tests := []struct {
		got, want []string
	}{
		{openCommand("darwin", "https://example.com/"), []string{"open", "https://example.com/"}},
		{openCommand("linux", "https://example.com/"), []string{"xdg-open", "https://example.com/"}},
		{revealCommand("darwin", "/a/b.gpx"), []string{"open", "-R", "/a/b.gpx"}},
		{revealCommand("windows", `C:\a\b.gpx`), []string{"explorer", `/select,C:\a\b.gpx`}},
		{revealCommand("linux", "/a/b.gpx"), []string{"xdg-open", "/a"}},
	}
	for _, test := range tests {
		if !reflect.DeepEqual(test.got, test.want) {
			t.Errorf("got %q, want %q", test.got, test.want)
		}
	}
}
