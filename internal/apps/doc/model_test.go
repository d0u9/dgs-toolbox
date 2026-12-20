package doc

import (
	"errors"
	"strings"
	"testing"

	docweb "dgs-toolbox/internal/apps/doc/web"
)

func TestModelShowsEveryConfiguredTree(t *testing.T) {
	m := NewModel(docweb.Settings{Trees: []docweb.Tree{
		{Name: "books", Root: "/Volumes/assets/12-PDFs & Books"},
		{Name: "docs", Root: "/Volumes/archived/05-Docs"},
	}})
	view := m.View()
	for _, want := range []string{
		"Tree books  /Volumes/assets/12-PDFs & Books",
		"Tree docs   /Volumes/archived/05-Docs",
	} {
		if !strings.Contains(view, want) {
			t.Errorf("view does not show %q: %s", want, view)
		}
	}
	// Every root starts in the same column.
	column := -1
	for _, line := range strings.Split(view, "\n") {
		at := strings.Index(line, "/Volumes/")
		if at < 0 {
			continue
		}
		if column >= 0 && at != column {
			t.Errorf("roots are not aligned: %s", view)
		}
		column = at
	}
}

func TestBrowserOpenFailureIsShown(t *testing.T) {
	model := NewModel(docweb.Settings{})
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
