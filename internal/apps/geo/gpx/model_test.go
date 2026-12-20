package gpx

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestSummaryViewShowsDurationDistanceAndStops(t *testing.T) {
	view := summaryView(&Summary{Name: "walk", Distance: 12345, Duration: 2*time.Hour + 5*time.Minute, Stops: 1})
	for _, want := range []string{"walk", "2h 05m", "12.3 km", "1 stop"} {
		if !strings.Contains(view, want) {
			t.Fatalf("summary %q lacks %q", view, want)
		}
	}
	if !strings.Contains(summaryView(nil), "Focus a track") {
		t.Fatal("no hint without a focused track")
	}
}

func TestBrowserOpenFailureIsShown(t *testing.T) {
	model := New(Settings{})
	active, _ := model.Update(servedMsg{url: "http://example.test"})
	active, _ = active.Update(browserOpenedMsg{err: errors.New("browser unavailable")})
	if !strings.Contains(active.View(), "Open page failed") || !strings.Contains(active.View(), "http://example.test") {
		t.Fatal("browser failure hid the running page")
	}
	active, _ = active.Update(browserOpenedMsg{})
	if strings.Contains(active.View(), "Open page failed") {
		t.Fatal("successful retry did not clear failure")
	}
}
