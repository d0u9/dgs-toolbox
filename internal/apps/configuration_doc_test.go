package apps_test

import (
	docsettings "dgs-toolbox/internal/apps/doc/settings"
	"os"
	"path/filepath"
	"testing"

	"dgs-toolbox/internal/doc/dates"
)

func TestDocDateOrder(t *testing.T) {
	config, err := LoadPath(writeConfig(t, `{}`))
	if err != nil || docsettings.Of(config).DocDateOrder() != dates.DMY {
		t.Fatalf("default: %v %v", err, docsettings.Of(config).DocDateOrder())
	}
	config, err = LoadPath(writeConfig(t, `{"doc": {"date_order": "mdy"}}`))
	if err != nil || docsettings.Of(config).DocDateOrder() != dates.MDY {
		t.Fatalf("mdy: %v %v", err, docsettings.Of(config).DocDateOrder())
	}
	if _, err := LoadPath(writeConfig(t, `{"doc": {"date_order": "YMD"}}`)); err == nil {
		t.Fatal("YMD accepted")
	}
}

func TestDocOldKeysAreRefused(t *testing.T) {
	for _, body := range []string{
		`{"doc": {"targets": {"icloud": "~/Docs"}}}`,
		`{"doc": {"root": "/x"}}`,
		`{"doc": {"cache_dir": "/x"}}`,
	} {
		if _, err := LoadPath(writeConfig(t, body)); err == nil {
			t.Errorf("accepted %s", body)
		}
	}
}

func TestDocTrees(t *testing.T) {
	home, _ := os.UserHomeDir()
	config, err := LoadPath(writeConfig(t, `{"doc": {"trees": {"papers": "~/P", "books": "/B"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	trees := docsettings.Of(config).DocTrees()
	if len(trees) != 2 || trees[0].Name != "books" || trees[1].Root != filepath.Join(home, "P") {
		t.Fatalf("%+v", trees)
	}
	if _, err := docsettings.Of(config).DocTreeNamed(""); err == nil {
		t.Fatal("no name chose among two")
	}
	if tr, err := docsettings.Of(config).DocTreeNamed("papers"); err != nil || tr.Name != "papers" {
		t.Fatalf("%+v %v", tr, err)
	}
	one, err := LoadPath(writeConfig(t, `{"doc": {"trees": {"papers": "/P"}}}`))
	if err != nil || docsettings.Of(one).DocRoot() != "/P" {
		t.Fatalf("one tree: root %q, %v", docsettings.Of(one).DocRoot(), err)
	}
	if docsettings.Of(config).DocRoot() != "" {
		t.Fatalf("two trees: root %q, want none", docsettings.Of(config).DocRoot())
	}
}

func TestDocKeepOriginal(t *testing.T) {
	for _, value := range []string{"true", "false"} {
		c, err := LoadPath(writeConfig(t, `{"doc":{"keep_original":`+value+`}}`))
		if err != nil || docsettings.Part.Get(c).KeepOriginal == nil || *docsettings.Part.Get(c).KeepOriginal != (value == "true") {
			t.Fatalf("%s: %v", value, err)
		}
	}
	c, err := LoadPath(writeConfig(t, `{"doc":{}}`))
	if err != nil || docsettings.Part.Get(c).KeepOriginal != nil {
		t.Fatalf("unset: %v", err)
	}
	if _, err := LoadPath(writeConfig(t, `{"doc":{"keep_original":"yes"}}`)); err == nil {
		t.Fatal("accepted string retention setting")
	}
}
