package processgate

import (
	"bytes"

	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func receive(root string, p publication, input io.Reader) error {
	args := p.arguments()
	cmd := exec.Command("/bin/sh", "-c", args[len(args)-1])
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "HOME="+root)
	cmd.Stdin = input
	out, err := cmd.Output()
	if err != nil && cmd.ProcessState == nil {
		return err
	}
	return receiverResult(cmd.ProcessState.ExitCode(), string(out))
}

func TestReceiver(t *testing.T) {
	root := t.TempDir()
	p := publication{"alice@host-a", "~/one/two/a ' $(touch injected) * \\ file", bytes.Repeat([]byte{0, 255, 10}, 30000), 0600, false}
	args := p.arguments()
	if !slices.Contains(args, "--") || strings.Contains(strings.Join(args, " "), p.name) {
		t.Fatal("unsafe arguments")
	}
	if err := receive(root, p, p.input()); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(root, p.name[2:])
	check := func() {
		t.Helper()
		got, err := os.ReadFile(name)
		if err != nil || !bytes.Equal(got, p.data) {
			t.Fatal("wrong contents", err)
		}
		for f, m := range map[string]os.FileMode{name: p.mode, filepath.Dir(name): 0700} {
			info, err := os.Stat(f)
			if err != nil || info.Mode().Perm() != m {
				t.Fatal(f, info, err)
			}
		}
	}
	check()
	if err := receive(root, p, p.input()); err == nil {
		t.Fatal("accepted existing file")
	}
	p.force = true
	if err := receive(root, p, io.LimitReader(p.input(), 256)); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatal("accepted truncation", err)
	}
	check()
	p.mode = 0400
	p.data = nil
	if err := receive(root, p, p.input()); err != nil {
		t.Fatal(err)
	}
	check()
	if files, err := os.ReadDir(filepath.Dir(name)); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if _, err := os.Stat(filepath.Join(root, "injected")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("shell injection")
	}
	if err := os.Symlink("one", filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"alias", "alias/file", "one"} {
		p.name = bad
		if err := receive(root, p, p.input()); err == nil {
			t.Fatal("accepted", bad)
		} else if strings.HasPrefix(bad, "alias") && !strings.Contains(err.Error(), "symbolic link") {
			t.Fatal(err)
		}
	}
}

func TestConcurrentCreate(t *testing.T) {
	root := t.TempDir()
	done := make(chan error, 2)
	for _, value := range []string{"first", "second"} {
		go func() {
			p := publication{"host-a", "key", []byte(value), 0600, false}
			done <- receive(root, p, p.input())
		}()
	}
	a, b := <-done, <-done
	if (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
}

func TestRejectUnsafeInput(t *testing.T) {
	for _, name := range []string{"", "/", "~", "~alice/file", "~/", "../key", "dir/../file", "x/", "x\n", "~//file", "./file"} {
		if CheckPath(name) == nil {
			t.Errorf("accepted %q", name)
		}
	}
	for _, target := range []string{"-oOption", "a@-host", "a;cmd", "host a", "@host", ""} {
		if CheckTarget(target) == nil {
			t.Errorf("accepted %q", target)
		}
	}
}
func TestConfirmationAfterBanner(t *testing.T) {
	var r response
	for _, part := range []string{strings.Repeat("banner", 1000), "pub", "lished\n"} {
		if n, err := r.Write([]byte(part)); err != nil || n != len(part) {
			t.Fatal(n, err)
		}
	}
	if receiverResult(0, string(r)) != nil || receiverResult(0, "banner\npublished\n") != nil || receiverResult(255, string(r)) == nil || receiverResult(0, "no confirmation") == nil {
		t.Fatal("confirmation protocol")
	}
	if (sshOperation{reply: &r}).command().stderr != os.Stderr {
		t.Fatal("missing SSH diagnostics")
	}
}
