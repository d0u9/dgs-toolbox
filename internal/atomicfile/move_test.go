package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestMoveExclusive(t *testing.T) {
	unsupported := func(string, string) error { return syscall.ENOTSUP }
	cases := map[string]struct {
		rename, link   func(string, string) error
		destination    bool
		readOnlySource bool
		want           error
		moved          bool
	}{
		"rename":                  {rename: RenameExclusive, link: LinkExclusive, moved: true},
		"link where no rename":    {rename: unsupported, link: LinkExclusive, moved: true},
		"existing destination":    {rename: unsupported, link: LinkExclusive, destination: true, want: os.ErrExist},
		"neither operation":       {rename: unsupported, link: unsupported, want: ErrNoExclusiveRename},
		"source left after links": {rename: unsupported, link: LinkExclusive, readOnlySource: true, want: ErrSourceLeft},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sources := filepath.Join(dir, "sources")
			from, to := filepath.Join(sources, "picture.jpg"), filepath.Join(dir, "picture.jpg")
			if err := os.Mkdir(sources, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(from, []byte("new"), 0o600); err != nil {
				t.Fatal(err)
			}
			if c.destination {
				if err := os.WriteFile(to, []byte("old"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if c.readOnlySource {
				if err := os.Chmod(sources, 0o555); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(sources, 0o755) })
			}
			err := moveExclusive(from, to, c.rename, c.link)
			if c.want == nil && err != nil || c.want != nil && !errors.Is(err, c.want) {
				t.Fatalf("MoveExclusive = %v, want %v", err, c.want)
			}
			if got, _ := os.ReadFile(to); c.moved && string(got) != "new" || c.destination && string(got) != "old" {
				t.Fatalf("destination holds %q", got)
			}
			if _, err := os.Lstat(from); c.moved && err == nil {
				t.Fatal("source left after a move")
			}
		})
	}
}

// A rename refused for permission is that failure, not a filesystem without
// exclusive rename; a hard link refused with EPERM is a filesystem without
// hard links.
func TestPermissionErrorsByOperation(t *testing.T) {
	if Unsupported(syscall.EPERM) {
		t.Error("a rename's EPERM read as unsupported")
	}
	if !LinkUnsupported(syscall.EPERM) {
		t.Error("a link's EPERM read as a failure")
	}
}

// Where the filesystem can refuse an existing name in neither way, Move
// checks first and still refuses a taken name.
func TestMoveChecksWhereNothingRefuses(t *testing.T) {
	dir := t.TempDir()
	from, taken, free := filepath.Join(dir, "a.gpx"), filepath.Join(dir, "b.gpx"), filepath.Join(dir, "c.gpx")
	for _, path := range []string{from, taken} {
		if err := os.WriteFile(path, []byte(path), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	none := func(string, string) error { return ErrNoExclusiveRename }
	if err := move(from, taken, none); !errors.Is(err, os.ErrExist) {
		t.Fatalf("taken name: %v", err)
	}
	if data, _ := os.ReadFile(taken); string(data) != taken {
		t.Fatal("taken file was replaced")
	}
	if err := move(from, free, none); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(free); err != nil {
		t.Fatal(err)
	}
}
