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
		mover          Mover
		destination    bool
		readOnlySource bool
		want           error
		moved          bool
	}{
		"rename":                  {mover: Mover{Rename: RenameExclusive, Link: LinkExclusive}, moved: true},
		"link where no rename":    {mover: Mover{Rename: unsupported, Link: LinkExclusive}, moved: true},
		"existing destination":    {mover: Mover{Rename: unsupported, Link: LinkExclusive}, destination: true, want: os.ErrExist},
		"neither operation":       {mover: Mover{Rename: unsupported, Link: unsupported}, want: ErrNoExclusiveRename},
		"source left after links": {mover: Mover{Rename: unsupported, Link: LinkExclusive}, readOnlySource: true, want: ErrSourceLeft},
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
			err := c.mover.MoveExclusive(from, to)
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
