package processgate

import (
	"context"
	"path/filepath"
	"runtime"
)

type Desktop struct{}

func quickLookCommand(goos, path string) []string {
	if goos == "darwin" {
		return []string{"qlmanage", "-p", path}
	}
	return openCommand(goos, path)
}

func openCommand(goos, target string) []string {
	switch goos {
	case "darwin":
		return []string{"open", target}
	case "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", target}
	}
	return []string{"xdg-open", target}
}

func revealCommand(goos, path string) []string {
	switch goos {
	case "darwin":
		return []string{"open", "-R", path}
	case "windows":
		return []string{"explorer", "/select," + path}
	}
	return []string{"xdg-open", filepath.Dir(path)}
}

func (Desktop) Open(target string) error      { return launch(openCommand(runtime.GOOS, target)) }
func (Desktop) QuickLook(target string) error { return launch(quickLookCommand(runtime.GOOS, target)) }
func (Desktop) Reveal(target string) error    { return launch(revealCommand(runtime.GOOS, target)) }

type desktopOperation struct{ argv []string }

func (d desktopOperation) command() invocation {
	return invocation{program: d.argv[0], args: d.argv[1:], detach: true}
}
func launch(argv []string) error {
	_, err := Run(context.Background(), desktopOperation{argv})
	return err
}
