package conf

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/d0u9/rhumb/engine"
	"github.com/d0u9/rhumb/target"
	"github.com/d0u9/rhumb/validate"
)

func TestGeneratorExampleLoadsValidatesAndRenders(t *testing.T) {
	root, secrets := examplesRoot(t)
	loaded, err := engine.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if issues := validate.Check(engine.CheckInput(loaded)); len(issues) > 0 {
		t.Fatal(issues)
	}
	targets := target.List(loaded.Resolved, loaded.Derived)
	if len(targets) == 0 {
		t.Fatal("example has no render targets")
	}
	renderer := engine.Renderer{Data: loaded, RootPath: root, Secrets: engine.SecretsAt(secrets)}
	for _, tg := range targets {
		if tg.Broken != "" {
			t.Fatal(tg.Broken)
		}
		files, err := renderer.RenderTarget(tg.Instance)
		if err != nil || len(files) == 0 {
			t.Fatalf("render %s: %v", tg.Instance, err)
		}
	}
	var report bytes.Buffer
	if err := exportAction(strings.NewReader(""), &report, io.Discard, []string{"*"}, confFlags("export", map[string]any{"to": t.TempDir(), "yes": true}), configFor(root, secrets)); err != nil {
		t.Fatalf("export: %v\n%s", err, &report)
	}
}
