package processgate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// Rsync owns one export's private OpenSSH control socket. A short idle
// timeout also bounds the master's lifetime if the client is interrupted.
type Rsync struct {
	dest Destination
	dir  string
}

var safeSocket = regexp.MustCompile(`^/[a-zA-Z0-9_./-]+$`)

func (r *Rsync) open(d Destination) error {
	if d == (Destination{}) {
		return errors.New("missing export destination")
	}
	if r.dir != "" {
		if r.dest != d {
			return errors.New("export destination changed")
		}
		return nil
	}
	dir, err := os.MkdirTemp("", "dg")
	if err != nil {
		return err
	}
	r.dir, r.dest = dir, d
	// rsync splits --rsh into words and OpenSSH expands tokens in paths.
	if !safeSocket.MatchString(dir) {
		r.Close()
		return errors.New("unsafe SSH control directory")
	}
	return nil
}

func (r *Rsync) socket() string { return filepath.Join(r.dir, "s") }

func (r *Rsync) options() string {
	return "-oControlMaster=auto -oControlPersist=15s -oControlPath=" + r.socket()
}

func (r *Rsync) Close() {
	if r.dir == "" {
		return
	}
	if info, err := os.Lstat(r.socket()); err == nil && info.Mode()&os.ModeSocket != 0 {
		_, _ = Run(context.Background(), closeOperation{r.dest, r.socket()})
	}
	_ = os.RemoveAll(r.dir)
	r.dir = ""
}
