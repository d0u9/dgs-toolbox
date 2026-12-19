package processgate

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func runTreeReceiver(t *testing.T, root string, d Destination, input io.Reader) int {
	t.Helper()
	spec := (treeOperation{dest: d, input: input}).command()
	if strings.Contains(strings.Join(spec.args, " "), d.name) {
		t.Fatal("destination in shell command")
	}
	cmd := exec.Command("/bin/sh", "-c", spec.args[len(spec.args)-1])
	cmd.Dir = root
	cmd.Stdin = spec.stdin
	if err := cmd.Run(); err != nil && cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return cmd.ProcessState.ExitCode()
}

func TestTreeReceiverRollback(t *testing.T) {
	root := t.TempDir()
	d, err := ParseDestination("host-a:one ' $(touch injected)")
	if err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(root, d.name)
	if err := os.Mkdir(live, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ctl", "first", "obsolete"} {
		if err := os.WriteFile(filepath.Join(live, name), []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := parseSnapshot(d, "ctl", []byte("marked\nold"))
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256([]byte("new"))
	managed := []string{"first", "obsolete", "last", "ctl"}
	run := func(state Snapshot, content string, want int) {
		t.Helper()
		header, err := state.header(managed)
		if err != nil {
			t.Fatal(err)
		}
		newDir := filepath.Join(root, ".dgs-test", "new")
		if err := os.MkdirAll(newDir, 0700); err != nil {
			t.Fatal(err)
		}
		input := fmt.Sprintf("%s\nctl\npublish\n.dgs-test\nentry\n\n%s", d.name, header)
		for _, entry := range []string{"first", "ctl"} {
			if err := os.WriteFile(filepath.Join(newDir, entry), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			input += fmt.Sprintf("%x\n0600\n%s\n", digest, entry)
		}
		code := runTreeReceiver(t, root, d, strings.NewReader(input+"end\ndone\n"))
		if code != want {
			t.Fatalf("exit %d, want %d", code, want)
		}
	}
	run(s, "truncated", 42)
	changed := s
	changed.content = []byte("another")
	run(changed, "new", 46)
	if err := os.Symlink("first", filepath.Join(live, "last")); err != nil {
		t.Fatal(err)
	}
	run(s, "new", 45)
	for _, name := range []string{"ctl", "first", "obsolete"} {
		if got, err := os.ReadFile(filepath.Join(live, name)); err != nil || string(got) != "old" {
			t.Fatal("lost", name, err)
		}
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 1 {
		t.Fatal("leaked staging data, lock or injection", entries, err)
	}
}

func TestTreeProtocolRejectsUnsafeMetadata(t *testing.T) {
	d, err := ParseDestination("host-a:out")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Child("../other"); err == nil {
		t.Fatal("accepted traversal")
	}
	if _, err := parseSnapshot(d, "ctl", []byte("banner\nmissing\n")); err == nil {
		t.Fatal("accepted malformed probe")
	}
	s, err := parseSnapshot(d, "ctl", []byte("missing\n"))
	if err != nil || s.Exists() || s.Marker() != nil {
		t.Fatal("invalid missing identity")
	}
	for _, entry := range []string{"../other", "ctl", "a b", "x\ny", "*", ""} {
		if _, err := s.header([]string{"ctl", entry}); err == nil {
			t.Fatal("accepted", entry)
		}
	}
}

func TestNestedTreeReceiverRechecksOwnershipAndRollsBack(t *testing.T) {
	root := t.TempDir()
	d, err := ParseDestination("host-a:bundle")
	if err != nil {
		t.Fatal(err)
	}
	s, err := parseSnapshot(d, "ctl", []byte("marked\nold"))
	if err != nil {
		t.Fatal(err)
	}
	s.ownership = ".owned"
	const first = "data/a file"
	const obsolete = "data/old"
	const collision = "data/user"
	s.previous = []byte("ctl\n" + first + "\n" + obsolete + "\n")
	managed := []string{"ctl", first, obsolete, "other/new", collision, s.ownership}
	header, err := s.header(managed)
	if err != nil {
		t.Fatal(err)
	}
	write := func(dir, file, content string) {
		t.Helper()
		path := filepath.Join(root, dir, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range []string{"ctl", first, obsolete, collision} {
		write(d.name, file, "old")
	}
	run := func(list string, want int) {
		t.Helper()
		write(d.name, s.ownership, list)
		input := fmt.Sprintf("%s\nctl\npublish\n.dgs-test\nentry\n\n%s", d.name, header)
		for _, file := range []string{"ctl", first, "other/new", collision, s.ownership} {
			write(".dgs-test/new", file, "new")
			input += fmt.Sprintf("%x\n0600\n%s\n", sha256.Sum256([]byte("new")), file)
		}
		if got := runTreeReceiver(t, root, d, strings.NewReader(input+"end\ndone\n")); got != want {
			t.Fatalf("exit %d, want %d", got, want)
		}
		for _, file := range []string{"ctl", first, obsolete, collision} {
			if got, err := os.ReadFile(filepath.Join(root, d.name, file)); err != nil || string(got) != "old" {
				t.Fatal("lost", file, err)
			}
		}
		if _, err := os.Lstat(filepath.Join(root, d.name, "other")); !os.IsNotExist(err) {
			t.Fatal("leaked directory", err)
		}
	}
	run(string(s.previous)+collision+"\n", 46)
	run(string(s.previous), 41)
}
