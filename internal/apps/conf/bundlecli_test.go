package conf

import (
	"bytes"
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"encoding/json"
	"io"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// --bundle refuses the destinations and flags that belong to other exports,
// and --download is only an answer to --bundle.
func TestExportAction_BundleFlags(t *testing.T) {
	g := configFor(buildExportableRoot(t))
	for _, c := range []struct {
		flags map[string]any
		want  string
	}{
		{map[string]any{"bundle": true, "zip": "x.zip"}, "does not take --zip"},
		{map[string]any{"bundle": true, "to": "-"}, "cannot write to stdout"},
		{map[string]any{"bundle": true, "format": "yaml"}, "--bundle does not"},
		{map[string]any{"bundle": true, "to": t.TempDir(), "download": "later"}, `unknown download "later"`},
		{map[string]any{"to": t.TempDir(), "download": "build"}, "it needs --bundle"},
		{map[string]any{"to": t.TempDir(), "label-prefix": "example"}, "--label-prefix chooses"},
	} {
		err := exportAction(strings.NewReader(""), &bytes.Buffer{}, io.Discard, []string{"node:srv"}, confFlags("export", c.flags), g)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("flags %v: err = %v, want %q", c.flags, err, c.want)
		}
	}
}

// A bundle that cannot be built stops the export before anything is written.
func TestExportAction_BundleRefusedWritesNothing(t *testing.T) {
	g := configFor(buildExportableRoot(t))
	dest := t.TempDir()
	flags := map[string]any{"bundle": true, "to": dest, "yes": true}
	err := exportAction(strings.NewReader(""), &bytes.Buffer{}, io.Discard, []string{"node:srv"}, confFlags("export", flags), g)
	if err == nil || !strings.Contains(err.Error(), "no host section in deploy.yaml") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dest); len(entries) != 0 {
		t.Fatalf("refused export wrote %v", entries)
	}
	if _, err := os.Stat(filepath.Join(dest, "bundles")); err == nil {
		t.Fatal("refused export wrote a bundle")
	}
}

// writeBundleExport writes one instance's export, as an export would leave
// it, with how its program is started.
func writeBundleExport(t *testing.T) (export string) {
	t.Helper()
	export = t.TempDir()
	os.WriteFile(filepath.Join(export, "app.conf"), []byte("port = 8080\n"), 0o600)
	os.WriteFile(filepath.Join(export, "manifest.yaml"), []byte(`schema: 1
node: node-1
instance: node-1-demo
service: demo
runtime: host
dir: /srv/example/demo
files:
  - path: app.conf
host:
  binary:
    name: demo
    release:
      github: example/demo
      version: latest
      url: demo-{target}.tar.gz
      targets: {linux/amd64: x86_64}
  command: ["{bin}/demo", "-c", "{conf}/app.conf"]
`), 0o600)
	return export
}

// dgs conf bundle builds what rhumb deploy build builds, from the export alone.
func TestBundleAction_ReadsOnlyTheExport(t *testing.T) {
	export := writeBundleExport(t)
	bin := filepath.Join(t.TempDir(), "demo")
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)
	flags := map[string]any{"platform": "linux/amd64", "bin": bin}

	var g config.Config
	flags["to"] = filepath.Join(t.TempDir(), "b")
	var out bytes.Buffer
	if err := rhumbAction("deploy", "build")(nil, &out, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, flags), g); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"ctl", "mnt/bin/demo", "mnt/app.conf", "manifest.yaml"} {
		if _, err := os.Stat(filepath.Join(flags["to"].(string), f)); err != nil {
			t.Errorf("bundle lacks %s", f)
		}
	}
	if !strings.Contains(out.String(), "ctl install") {
		t.Errorf("output = %q", out.String())
	}
}

// conf.label_prefix reaches the bundle's ctl, and the flags override it for one
// run.
func TestBundleAction_LabelPrefix(t *testing.T) {
	export := writeBundleExport(t)
	bin := filepath.Join(t.TempDir(), "demo")
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)
	var g config.Config
	confsettings.Part.Update(&g, func(part *confsettings.Conf) { part.LabelPrefix = "example" })
	for _, c := range []struct {
		flags map[string]any
		want  []string
	}{
		{map[string]any{}, []string{"DIR='/srv/example/demo'\n", "LABEL=example.node-1.node-1-demo\n", "written by dgs.", "# dgs-bundle: $DIR"}},
		{map[string]any{"label-prefix": "example-b", "tool": "example"}, []string{"DIR='/srv/example/demo'\n", "LABEL=example-b.node-1.node-1-demo\n", "written by example.", "# example-bundle: $DIR"}},
	} {
		c.flags["platform"], c.flags["bin"] = "linux/amd64", bin
		c.flags["to"] = filepath.Join(t.TempDir(), "b")
		if err := rhumbAction("deploy", "build")(nil, &bytes.Buffer{}, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, c.flags), g); err != nil {
			t.Fatal(err)
		}
		ctl, _ := os.ReadFile(filepath.Join(c.flags["to"].(string), "ctl"))
		for _, w := range c.want {
			if !strings.Contains(string(ctl), w) {
				t.Errorf("flags %v: ctl lacks %q", c.flags, w)
			}
		}
	}
}

// export --bundle and the inspect page's Bundle format start from the same
// conf settings as dgs conf bundle.
func TestBundleOptions_FromConf(t *testing.T) {
	var g config.Config
	confsettings.Part.Update(&g, func(part *confsettings.Conf) {
		part.LabelPrefix = "example"
	})
	opt, err := bundleOptions(confFlags("export", map[string]any{"download": "build", "go-toolchain": "/opt/example/bin/go"}), g)
	if err != nil {
		t.Fatal(err)
	}
	if opt.LabelPrefix != "example" || opt.Download != "build" || opt.GoToolchain != "/opt/example/bin/go" {
		t.Errorf("bundleOptions = %+v", opt)
	}
	m := InspectModel{bundleBase: configBundleOptions(g)}
	if got := m.bundleOptions("install"); got.LabelPrefix != "example" || got.Download != "install" {
		t.Errorf("inspect bundleOptions = %+v", got)
	}
}

// A bundle built under another label prefix is rebuilt only with --overwrite.
func TestBundleAction_OverwriteRelabels(t *testing.T) {
	export := writeBundleExport(t)
	var g config.Config
	confsettings.Part.Update(&g, func(part *confsettings.Conf) { part.LabelPrefix = "example" })
	to := t.TempDir()
	os.WriteFile(filepath.Join(to, "ctl"), []byte("#!/bin/sh\nLABEL=rhumb.node-1.node-1-demo\n"), 0o755)
	bin := filepath.Join(t.TempDir(), "demo")
	os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755)
	flags := map[string]any{"to": to, "platform": "linux/amd64", "bin": bin}
	if err := rhumbAction("deploy", "build")(nil, &bytes.Buffer{}, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, flags), g); err == nil || !strings.Contains(err.Error(), "another bundle") {
		t.Fatalf("without --overwrite: err = %v", err)
	}
	flags["relabel"] = true
	if err := rhumbAction("deploy", "build")(nil, &bytes.Buffer{}, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, flags), g); err != nil {
		t.Fatal(err)
	}
	if ctl, _ := os.ReadFile(filepath.Join(to, "ctl")); !strings.Contains(string(ctl), "LABEL=example.node-1.node-1-demo\n") {
		t.Error("ctl was not rebuilt under the new prefix")
	}
}

func TestBundleAction_Refusals(t *testing.T) {
	export := writeBundleExport(t)
	g := config.Config{}
	if err := rhumbAction("deploy", "build")(nil, &bytes.Buffer{}, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, map[string]any{}), g); err == nil || !strings.Contains(err.Error(), "--to") {
		t.Errorf("no --to: err = %v", err)
	}
	flags := map[string]any{"to": filepath.Join(t.TempDir(), "b"), "download": "later"}
	if err := rhumbAction("deploy", "build")(nil, &bytes.Buffer{}, io.Discard, []string{export}, rhumbTestFlags([]string{"deploy", "build"}, flags), g); err == nil || !strings.Contains(err.Error(), `unknown download "later"`) {
		t.Errorf("bad --download: err = %v", err)
	}
}

// bundle-gc lists a shim whose bundle was deleted, leaves one whose bundle is
// there, and removes only with --yes.
func TestBundleGCAction(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	bundles := filepath.Join(home, "bundles")
	kept := filepath.Join(bundles, "kept")
	os.MkdirAll(kept, 0o755)
	os.WriteFile(filepath.Join(kept, "ctl"), []byte("#!/bin/sh\n"), 0o755)
	shims := filepath.Join(home, ".local", "bin")
	os.MkdirAll(shims, 0o755)
	gone := filepath.Join(shims, "demo-gone")
	os.WriteFile(gone, []byte("#!/bin/sh\n# dgs-bundle: "+filepath.Join(bundles, "gone")+"\n"), 0o755)
	os.WriteFile(filepath.Join(shims, "demo-kept"), []byte("#!/bin/sh\n# dgs-bundle: "+kept+"\n"), 0o755)

	var out bytes.Buffer
	if err := rhumbAction("deploy", "gc")(nil, &out, io.Discard, nil, rhumbTestFlags([]string{"deploy", "gc"}, map[string]any{}), config.Config{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "demo-gone") || strings.Contains(out.String(), "demo-kept") || !strings.Contains(out.String(), "--yes") {
		t.Fatalf("listing = %q", out.String())
	}
	if _, err := os.Stat(gone); err != nil {
		t.Fatal("listing removed the shim")
	}

	if err := rhumbAction("deploy", "gc")(nil, &bytes.Buffer{}, io.Discard, nil, rhumbTestFlags([]string{"deploy", "gc"}, map[string]any{"yes": true}), config.Config{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(gone); err == nil {
		t.Fatal("--yes left the shim")
	}
	out.Reset()
	rhumbAction("deploy", "gc")(nil, &out, io.Discard, nil, rhumbTestFlags([]string{"deploy", "gc"}, map[string]any{}), config.Config{})
	if !strings.Contains(out.String(), "nothing left behind") {
		t.Fatalf("after removal = %q", out.String())
	}
}

func TestBundleToolOptions(t *testing.T) {
	g := config.Config{}
	opt, err := bundleOptions(confFlags("export", nil), g)
	if err != nil || opt.Tool != "dgs" {
		t.Fatalf("default tool = %q, %v", opt.Tool, err)
	}
	confsettings.Part.Update(&g, func(part *confsettings.Conf) { part.Tool = "example" })
	opt, err = bundleOptions(confFlags("export", nil), g)
	if err != nil || opt.Tool != "example" {
		t.Fatalf("configured tool = %q, %v", opt.Tool, err)
	}
	opt, err = bundleOptions(confFlags("export", map[string]any{"tool": "other"}), g)
	if err != nil || opt.Tool != "other" {
		t.Fatalf("override tool = %q, %v", opt.Tool, err)
	}
	m := newInspectModel("", "")
	m.bundleBase = configBundleOptions(g)
	if got := m.bundleOptions("install"); got.Tool != "example" {
		t.Fatal("TUI lost configured tool")
	}
}

// Where bundles are installed is in the inventory now, and a file that still says it
// is refused with where.
func TestInstallRootIsRefused(t *testing.T) {
	var c confsettings.Conf
	if err := json.Unmarshal([]byte(`{"install_root": "/srv/example"}`), &c); err == nil || !strings.Contains(err.Error(), "write dirs.host in the node's file") {
		t.Errorf("setting: %v", err)
	}
	i := slices.IndexFunc(settingFlags, func(f dgsapp.Flag) bool { return f.Name == "install-root" })
	if i < 0 {
		t.Fatal("no install-root flag")
	}
	if err := settingFlags[i].Apply(&config.Config{}, "/srv/example"); err == nil || !strings.Contains(err.Error(), "dirs.host") {
		t.Errorf("flag: %v", err)
	}
}

// A directory of host definitions is refused, in the file and as a flag, with
// where a definition goes now.
func TestServicesIsRefused(t *testing.T) {
	var c confsettings.Conf
	if err := json.Unmarshal([]byte(`{"services": "~/example"}`), &c); err == nil || !strings.Contains(err.Error(), "services/<service>/deploy.yaml") {
		t.Errorf("setting: %v", err)
	}
	if err := json.Unmarshal([]byte(`{"root": "~/example"}`), &c); err != nil {
		t.Errorf("without it: %v", err)
	}
	i := slices.IndexFunc(settingFlags, func(f dgsapp.Flag) bool { return f.Name == "services" })
	if i < 0 {
		t.Fatal("no services flag")
	}
	if err := settingFlags[i].Apply(&config.Config{}, "defs"); err == nil || !strings.Contains(err.Error(), "deploy.yaml") {
		t.Errorf("flag: %v", err)
	}
}
