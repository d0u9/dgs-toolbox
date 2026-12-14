//go:build unix

package cred

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestSendRejectsFIFOWithoutWaitingForWriter(t *testing.T) {
	f := newOpenFixture(t, "0")
	path := filepath.Join(f.vaultDir, "pipe.age")
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := vaultPlaintext(f.path, "pipe.age"); done <- err }()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), "regular vault file") {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		if file, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			file.Close()
		}
		t.Fatal("blocked opening FIFO")
	}
}
