//go:build darwin || linux

package gpxfile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestCreateNamedKeepsUmaskAndRefusesAnExistingGPX(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "trip.gpx")
	previous := syscall.Umask(0o027)
	defer syscall.Umask(previous)
	if err := CreateNamed(path, File{Name: "First trip"}, nil, nil, sampleTracks()); err != nil {
		t.Fatal(err)
	}
	if err := CreateNamed(path, File{Name: "Second trip"}, nil, nil, sampleTracks()); !errors.Is(err, ErrExists) {
		t.Fatalf("collision error = %v, want ErrExists", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 {
		t.Fatalf("GPX info = %v, %v", info, err)
	}
	if parsed, err := Open(path); err != nil || parsed.Name != "First trip" {
		t.Fatalf("published GPX = %+v, %v", parsed, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("files after publication = %v, %v", entries, err)
	}
}
