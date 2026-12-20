package conf

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dgs conf migrate node is rhumb's migrate node: without --apply it prints the
// plan and leaves the root as it was.
func TestMigrateAction_PrintsPlanWithoutWriting(t *testing.T) {
	root, secrets := buildExportableRoot(t)
	g := configFor(root, secrets)
	var out bytes.Buffer
	run := rhumbAction("migrate", "node")
	if err := run(nil, &out, io.Discard, nil, rhumbTestFlags([]string{"migrate", "node"}, map[string]any{"node": "from=srv,to=srv2"}), g); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "`srv` → `srv2`") {
		t.Fatalf("report = %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(root, "nodes", "srv2.yaml")); err == nil {
		t.Fatal("a plan without --apply moved the node file")
	}
}
