// Package desktop hands things to the operating system's own applications:
// a URL to the browser, a file to the file manager.
package desktop

import (
	"dgs-toolbox/internal/diagnostic"
	"dgs-toolbox/internal/processgate"
)

// Open opens a URL or file in its default application.
func Open(target string) error {
	return diagnostic.WithReason(processgate.Desktop{}.Open(target), "Desktop open failed")
}

// QuickLook previews a file in macOS Quick Look, or opens it in its default
// application where there is no Quick Look.
func QuickLook(path string) error {
	return processgate.Desktop{}.QuickLook(path)
}

// Reveal shows path in the file manager: selected inside its folder where the
// file manager supports that (macOS, Windows), otherwise its folder opened.
func Reveal(path string) error {
	return diagnostic.WithReason(processgate.Desktop{}.Reveal(path), "File manager reveal failed")
}
