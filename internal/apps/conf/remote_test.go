//go:build !windows

package conf

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/destination"
	"github.com/d0u9/rhumb/deploy"
)

// Run only the gate's fixed command in a disposable login directory.
func fakeSSH(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	bin := t.TempDir()
	t.Setenv("DGS_TEST_LOG", filepath.Join(bin, "calls"))
	shim := filepath.Join(bin, "ssh")
	writeFile(t, shim, `#!/bin/sh
cd "$HOME" || exit 1
for arg do
    case "$arg" in -oControlPath=*) socket=${arg#*=} ;; esac
done
printf '%s\n' "${socket:?missing private socket}" >> "$DGS_TEST_LOG"
while [ "$#" -gt 1 ]; do
    if [ "$1" = rsync ] && [ "$2" = --server ]; then
        [ -z "$DGS_TEST_INTERRUPT" ] || exit 12
        exec "$@"
    fi
    shift
done
command=$1
exec /bin/sh -c "$command"
`)
	if err := os.Chmod(shim, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	return home
}

func TestRemoteArtifact(t *testing.T) {
	home := fakeSSH(t)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "users.yaml"), "users:\n  alice: {}\n")
	writeFile(t, filepath.Join(root, "nodes/host-a.yaml"), "id: host-a\nowner: alice\nartifacts:\n  tools: {}\n")
	writeFile(t, filepath.Join(root, "artifacts/tools/artifact.yaml"), "files:\n  - copy: input\n  - tree: parts\n")
	writeFile(t, filepath.Join(root, "artifacts/tools/input"), "example")
	for i := range 10 {
		writeFile(t, filepath.Join(root, "artifacts/tools/parts", strconv.Itoa(i)), "part")
	}
	run := func(flag, dest string, overwrite bool) error {
		path := []string{"artifact", "export"}
		flags := rhumbTestFlags(path, map[string]any{flag: "alice@host-a:~/" + dest, "yes": true, "overwrite": overwrite})
		return rhumbAction(path...)(nil, io.Discard, io.Discard, []string{"node:host-a", "tools"}, flags, configFor(root, ""))
	}
	if err := run("to", "one two", false); err != nil {
		t.Fatal(err)
	}
	checkRemoteCalls(t, 1)
	if data, err := os.ReadFile(filepath.Join(home, "one two/artifacts/parts/9")); err != nil || string(data) != "part" {
		t.Fatal("nested artifact", err)
	}
	file := filepath.Join(home, "one two/artifacts/input")
	writeFile(t, file, "old")
	if err := run("to", "one two", false); err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "old" {
		t.Fatal("changed without consent")
	}
	if err := run("to", "one two", true); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(file); string(data) != "example" {
		t.Fatal("missing artifact")
	}
	if err := run("zip", "out.zip", false); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(filepath.Join(home, "out.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	if len(z.File) != 11 || z.File[0].Name != "artifacts/input" {
		t.Fatal("wrong archive")
	}
}

func TestRemoteFolder(t *testing.T) {
	home := fakeSSH(t)
	g := configFor(buildExportableRoot(t))
	flags := confFlags("export", map[string]any{"to": "host-a:out", "yes": true})
	var out bytes.Buffer
	if err := exportAction(nil, &out, io.Discard, []string{"node:srv"}, flags, g); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "out/files")); err != nil {
		t.Fatal(err)
	}
	if err := exportAction(nil, &out, io.Discard, []string{"node:srv"}, flags, g); err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Fatal(err)
	}
}

func TestRemoteBundle(t *testing.T) {
	home := fakeSSH(t)
	export, services := writeBundleExport(t)
	bin := filepath.Join(t.TempDir(), "demo")
	writeFile(t, bin, "example")
	var g config.Config
	confsettings.Part.Update(&g, func(c *confsettings.Conf) { c.Services = services })
	path := []string{"deploy", "build"}
	run := func() error {
		flags := rhumbTestFlags(path, map[string]any{"to": "host-a:bundle", "bin": bin, "platform": "linux/amd64"})
		return rhumbAction(path...)(nil, io.Discard, io.Discard, []string{export}, flags, g)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(home, "bundle")
	ctl := filepath.Join(dest, "ctl")
	if info, err := os.Stat(ctl); err != nil || info.Mode().Perm()&0100 == 0 {
		t.Fatal("missing executable", err)
	}
	writeFile(t, filepath.Join(dest, "keep"), "unmanaged")
	writeFile(t, filepath.Join(dest, "mnt/conf/user file"), "user content")
	list := filepath.Join(dest, deploy.HostManagedFile)
	previous, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, list, string(previous)+"mnt/conf/obsolete\n")
	writeFile(t, filepath.Join(dest, "mnt/conf/obsolete"), "obsolete")
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "mnt/conf/obsolete")); !os.IsNotExist(err) {
		t.Fatal("obsolete entry retained")
	}
	if data, _ := os.ReadFile(filepath.Join(dest, "keep")); string(data) != "unmanaged" {
		t.Fatal("unmanaged file changed")
	}
	if data, _ := os.ReadFile(filepath.Join(dest, "mnt/conf/user file")); string(data) != "user content" {
		t.Fatal("lost unmanaged nested file")
	}
	checkRemoteCalls(t, 2)
	writeFile(t, list, "ctl\n")
	writeFile(t, filepath.Join(dest, "mnt/bin/demo"), "user binary")
	if err := run(); err == nil {
		t.Fatal("overwrote unowned binary")
	}
	if data, _ := os.ReadFile(filepath.Join(dest, "mnt/bin/demo")); string(data) != "user binary" {
		t.Fatal("changed unowned binary")
	}
	writeFile(t, ctl, "LABEL=other\n")
	if err := run(); err == nil || !strings.Contains(err.Error(), "another bundle") {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(ctl); string(data) != "LABEL=other\n" {
		t.Fatal("replaced another bundle")
	}
}

func TestRemoteExportBundle(t *testing.T) {
	home := fakeSSH(t)
	g := configFor(buildExportableRoot(t))
	services := t.TempDir()
	writeFile(t, filepath.Join(services, "quicproxy.yaml"), "binary: {name: demo, path: /opt/example/demo}\ncommand: ['{bin}/demo']\n")
	confsettings.Part.Update(&g, func(c *confsettings.Conf) { c.Services = services })
	run := func(overwrite bool, in string) error {
		flags := confFlags("export", map[string]any{"bundle": true, "to": "host-a:out", "yes": in == "", "overwrite": overwrite})
		return exportAction(strings.NewReader(in), io.Discard, io.Discard, []string{"node:srv"}, flags, g)
	}
	if err := run(false, "n\n"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "out")); !os.IsNotExist(err) {
		t.Fatal("probe changed destination")
	}
	if err := run(false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, "out/bundles/ctl")); err != nil {
		t.Fatal(err)
	}
	if err := run(false, ""); err == nil || !strings.Contains(err.Error(), "--overwrite") {
		t.Fatal(err)
	}
	if err := run(true, ""); err != nil {
		t.Fatal(err)
	}
}

// A node with several bundles keeps each one's name, also when only one of
// them is selected, so that one never lands among the others.
func TestExportBundle_SeveralOnOneNode(t *testing.T) {
	root, secrets := buildExportableRoot(t)
	writeFile(t, filepath.Join(root, "nodes", "srv.yaml"), `id: srv
host: srv
platform: linux/amd64
instances:
  - {id: u-node-group-10, service: quicproxy, ports: {main: 443}}
  - {id: second, service: quicproxy, ports: {main: 9443}}
`)
	g := configFor(root, secrets)
	services := t.TempDir()
	writeFile(t, filepath.Join(services, "quicproxy.yaml"), "binary: {name: demo, path: /opt/example/demo}\ncommand: ['{bin}/demo']\n")
	confsettings.Part.Update(&g, func(c *confsettings.Conf) { c.Services = services })
	for selector, want := range map[string][]string{
		"node:srv":            {"second", "u-node-group-10"},
		"instance:srv/second": {"second"},
	} {
		dest := t.TempDir()
		flags := confFlags("export", map[string]any{"bundle": true, "to": dest, "yes": true})
		if err := exportAction(nil, io.Discard, io.Discard, []string{selector}, flags, g); err != nil {
			t.Fatal(selector, err)
		}
		got, err := filepath.Glob(filepath.Join(dest, "bundles", "quicproxy", "*", deploy.IdentityFile))
		if err != nil {
			t.Fatal(err)
		}
		for i := range got {
			got[i] = filepath.Base(filepath.Dir(got[i]))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: bundles = %v, want %v", selector, got, want)
		}
	}
}

func TestRemoteDeltaAndInterruption(t *testing.T) {
	home := fakeSSH(t)
	bin := t.TempDir()
	stats := filepath.Join(bin, "stats")
	shim := filepath.Join(bin, "rsync")
	t.Setenv("DGS_TEST_PATH", os.Getenv("PATH"))
	t.Setenv("DGS_TEST_STATS", stats)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	writeFile(t, shim, `#!/bin/sh
export PATH="$DGS_TEST_PATH" LC_ALL=C
exec rsync --stats "$@" > "$DGS_TEST_STATS"
`)
	if err := os.Chmod(shim, 0700); err != nil {
		t.Fatal(err)
	}
	export, services := writeBundleExport(t)
	var g config.Config
	confsettings.Part.Update(&g, func(c *confsettings.Conf) { c.Services = services })
	binFile := filepath.Join(t.TempDir(), "demo")
	data := strings.Repeat("abcdef01", 1<<17)
	writeFile(t, binFile, data)
	run := func() error {
		path := []string{"deploy", "build"}
		flags := rhumbTestFlags(path, map[string]any{"to": "alice@host-a:~/out dir/bundle", "bin": binFile, "platform": "linux/amd64"})
		return rhumbAction(path...)(nil, io.Discard, io.Discard, []string{export}, flags, g)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	writeFile(t, binFile, "X"+data[1:])
	if err := run(); err != nil {
		t.Fatal(err)
	}
	report, err := os.ReadFile(stats)
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`Matched data: ([0-9,]+)`).FindStringSubmatch(string(report))
	if len(match) != 2 {
		t.Fatal("missing rsync statistics")
	}
	n, err := strconv.Atoi(strings.ReplaceAll(match[1], ",", ""))
	if err != nil || n < len(data)/2 {
		t.Fatalf("matched %d bytes", n)
	}
	t.Logf("rsync matched %d bytes", n)
	t.Setenv("DGS_TEST_INTERRUPT", "1")
	writeFile(t, binFile, "replacement")
	if err := run(); err == nil || !strings.Contains(err.Error(), "rsync") {
		t.Fatal("expected rsync failure", err)
	}
	parent := filepath.Join(home, "out dir")
	got, err := os.ReadFile(filepath.Join(parent, "bundle/mnt/bin/demo"))
	if err != nil || string(got) != "X"+data[1:] {
		t.Fatal("live bundle changed after interruption", err)
	}
	if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
		t.Fatal("leaked staging directory", entries, err)
	}
}

func checkRemoteCalls(t *testing.T, exports int) {
	t.Helper()
	log, err := os.ReadFile(os.Getenv("DGS_TEST_LOG"))
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSuffix(string(log), "\n"), "\n")
	if len(calls) != 4*exports {
		t.Fatalf("%d SSH calls for %d exports", len(calls), exports)
	}
	for i, socket := range calls {
		if socket == "" || socket != calls[i-i%4] {
			t.Fatal("export did not share one control socket")
		}
		if _, err := os.Stat(filepath.Dir(socket)); !os.IsNotExist(err) {
			t.Fatal("control directory leaked")
		}
	}
}

func TestRemoteBatchTrees(t *testing.T) {
	home := fakeSSH(t)
	dirs := []string{"node-1/app/demo", "node-2/app/demo"}
	run := func(value string) {
		t.Helper()
		target, err := destination.Resolve("host-a:~/out dir")
		if err != nil {
			t.Fatal(err)
		}
		defer target.Close()
		plan, err := target.Plan(dirs, "ctl", "")
		if err != nil {
			t.Fatal(err)
		}
		err = plan.Publish(t.Context(), func(root string) (map[string][]string, error) {
			owned := make(map[string][]string)
			for _, dir := range dirs {
				file := filepath.Join(root, dir, "ctl")
				if value == "second" {
					if got, err := os.ReadFile(file); err != nil || string(got) != "first "+dir {
						t.Fatal("wrong identity", dir, err)
					}
				}
				writeFile(t, file, value+" "+dir)
				owned[dir] = []string{"ctl"}
			}
			return owned, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	run("first")
	run("second")
	checkRemoteCalls(t, 2)
	for _, dir := range dirs {
		if got, err := os.ReadFile(filepath.Join(home, "out dir", dir, "ctl")); err != nil || string(got) != "second "+dir {
			t.Fatal(dir, err)
		}
	}
}

func TestRemoteBundleKeepsForeignFiles(t *testing.T) {
	home := fakeSSH(t)
	g := configFor(buildExportableRoot(t))
	services := t.TempDir()
	writeFile(t, filepath.Join(services, "quicproxy.yaml"), "binary: {name: demo, path: /opt/example/demo}\ncommand: ['{bin}/demo']\n")
	confsettings.Part.Update(&g, func(c *confsettings.Conf) { c.Services = services })
	foreign := filepath.Join(home, "out/bundles/manifest.yaml")
	writeFile(t, foreign, "mine")
	flags := confFlags("export", map[string]any{"to": "host-a:out", "bundle": true, "yes": true, "overwrite": true})
	if err := exportAction(nil, io.Discard, io.Discard, []string{"node:srv"}, flags, g); err == nil {
		t.Fatal("replaced a directory that is not a bundle")
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "mine" {
		t.Fatal("foreign file lost", err)
	}
}
