package tree

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLayoutInitializationContract(t *testing.T) {
	for _, test := range []struct {
		name, marker, meta string
		recorded           bool
	}{
		{"", MarkerName, "", false},
		{"in-place", filepath.Join(MetaDir, MetaMarker), MetaDir, true},
	} {
		root := t.TempDir()
		if err := InitWithLayout(root, time.Unix(0, 0), test.name); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, test.marker)); err != nil {
			t.Fatal(err)
		}
		template, err := os.ReadFile(filepath.Join(root, test.meta, TemplatesDir, "id_card.yaml"))
		if err != nil || strings.Contains(string(template), "locked: true") != test.recorded {
			t.Fatalf("%q template does not match layout policy: %v", test.name, err)
		}
		items, err := os.Stat(filepath.Join(root, test.meta, ItemsDir))
		if test.recorded && (err != nil || !items.IsDir()) || !test.recorded && !os.IsNotExist(err) {
			t.Fatalf("%q items directory: %v", test.name, err)
		}
		store, err := Open(root)
		if err != nil || store.InPlace() != test.recorded {
			t.Fatalf("%q reopened with wrong layout: %v", test.name, err)
		}
	}
}
