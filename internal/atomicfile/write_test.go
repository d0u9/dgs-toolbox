package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestStagedPublicationStopsOnWriteOrCloseFailure(t *testing.T) {
	for _, failAt := range []string{"write", "close"} {
		t.Run(failAt, func(t *testing.T) {
			dir := t.TempDir()
			final := filepath.Join(dir, "trip.gpx")
			failure := errors.New("synthetic stage failure")
			original := openStageFile
			t.Cleanup(func() { openStageFile = original })
			openStageFile = func(dir string, options Options) (stagedFile, error) {
				file, err := original(dir, options)
				if err != nil {
					return nil, err
				}
				return failingStage{file, failAt, failure, func() {
					if _, err := os.Lstat(final); !errors.Is(err, os.ErrNotExist) {
						t.Errorf("final path visible while staging: %v", err)
					}
				}}, nil
			}
			err := WithStaged(dir, []byte("synthetic GPX"), Options{Pattern: ".trip.gpx.*.tmp", Umask: true, Mode: 0o644}, func(staged string) error {
				t.Error("attempted to publish a failed stage")
				return RenameExclusive(staged, final)
			})
			if !errors.Is(err, failure) {
				t.Fatalf("stage error = %v", err)
			}
			if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
				t.Fatalf("files after failure = %v, %v", entries, err)
			}
		})
	}
}

type failingStage struct {
	stagedFile
	failAt  string
	failure error
	observe func()
}

func (f failingStage) Write(data []byte) (int, error) {
	f.observe()
	if f.failAt == "write" {
		n, err := f.stagedFile.Write(data[:1])
		if err != nil {
			return n, err
		}
		return n, f.failure
	}
	return f.stagedFile.Write(data)
}

func (f failingStage) Close() error {
	f.observe()
	err := f.stagedFile.Close()
	if err == nil && f.failAt == "close" {
		return f.failure
	}
	return err
}

func TestStageRefusesUmaskWithoutMode(t *testing.T) {
	if _, err := Stage(t.TempDir(), []byte("x"), Options{Umask: true, Durability: Cache}); err == nil {
		t.Fatal("staged a file with no permissions")
	}
}
