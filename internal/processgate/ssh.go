package processgate

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"regexp"
	"strings"
	"unicode"
)

//go:embed common.sh
var common string

//go:embed receive.sh
var receiver string

type Publisher interface {
	Publish(context.Context, Destination, []byte, fs.FileMode, bool) error
}

type OpenSSH struct{}

var targetPattern = regexp.MustCompile(`^([a-zA-Z0-9_][a-zA-Z0-9_.-]*@)?[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

// Destination can only be populated after validating both fields.
type Destination struct{ target, name string }

func (d Destination) String() string { return d.target + ":" + d.name }
func ParseDestination(raw string) (Destination, error) {
	target, name, ok := strings.Cut(raw, ":")
	if !ok {
		return Destination{}, errors.New("expected [user@]host:remote-path")
	}
	if err := CheckTarget(target); err != nil {
		return Destination{}, err
	}
	if err := CheckPath(name); err != nil {
		return Destination{}, err
	}
	return Destination{target, name}, nil
}

func CheckTarget(target string) error {
	if !targetPattern.MatchString(target) {
		return errors.New("expected an SSH alias or user@alias")
	}
	return nil
}

func CheckPath(name string) error {
	if strings.IndexFunc(name, unicode.IsControl) >= 0 || strings.HasPrefix(name, "~") && !strings.HasPrefix(name, "~/") {
		return errors.New("invalid remote path")
	}
	relative := strings.TrimPrefix(name, "/")
	if strings.HasPrefix(name, "~/") {
		relative = strings.TrimPrefix(name, "~/")
	}
	if relative == "." || !fs.ValidPath(relative) {
		return errors.New("expected a remote filename without dot or empty components")
	}
	return nil
}

type publication struct {
	target, name string
	data         []byte
	mode         fs.FileMode
	force        bool
}

type sshOperation struct {
	publication
	reply *response
}

func (op sshOperation) command() invocation {
	return invocation{program: "ssh", args: op.arguments(), stdin: op.input(), stdout: op.reply, stderr: os.Stderr}
}

func (OpenSSH) Publish(ctx context.Context, d Destination, data []byte, mode fs.FileMode, force bool) error {
	if d == (Destination{}) {
		return errors.New("missing SSH destination")
	}
	if mode != mode.Perm() {
		return errors.New("invalid remote file permissions")
	}
	var reply response
	p := publication{d.target, d.name, data, mode, force}
	code, err := Run(ctx, sshOperation{p, &reply})
	if code < 0 && err != nil {
		return err
	}
	return receiverResult(code, string(reply))
}

const confirmation = "published\n"

// Only the tail is relevant, even after a large shell banner.
type response []byte

func (r *response) Write(p []byte) (int, error) {
	n := len(p)
	if n >= len(confirmation) {
		p = p[n-len(confirmation):]
	}
	*r = append(*r, p...)
	*r = (*r)[max(0, len(*r)-len(confirmation)):]
	return n, nil
}

func (p publication) arguments() []string {
	// Only the fixed receiver enters the login shell. All user input except
	// the validated SSH destination travels as data through stdin.
	return sshArguments(p.target, receiver)
}

const sshOptions = "-T -oStrictHostKeyChecking=yes -oClearAllForwardings=yes -oForwardAgent=no -oPermitLocalCommand=no -oEscapeChar=none"

func sshArguments(target, script string) []string {
	command := "/bin/sh -c '" + strings.ReplaceAll(common+script, "'", "'\\''") + "'"
	return append(strings.Fields(sshOptions), "--", target, command)
}

func (p publication) input() io.Reader {
	header := fmt.Sprintf("%s\n%04o\n%t\n%x\n", p.name, p.mode, p.force, sha256.Sum256(p.data))
	return io.MultiReader(strings.NewReader(header), bytes.NewReader(p.data))
}

func receiverResult(code int, reply string) error {
	if strings.HasSuffix(reply, confirmation) && code == 0 {
		return nil
	}
	switch code {
	case 46:
		return errors.New("remote directory changed or is locked; check before retrying")
	case 47:
		return errors.New("remote rollback failed; recover the backup shown by the receiver")
	case 48:
		return errors.New("remote directory published but cleanup failed")
	case 40:
		return errors.New("remote receiver could not prepare the destination or verify its permissions")
	case 41:
		return errors.New("remote file exists or atomic creation failed")
	case 42:
		return errors.New("remote SHA-256 verification failed or no supported checksum tool available")
	case 43:
		return errors.New("remote destination is not a regular file or a parent is unsafe")
	case 45:
		return errors.New("remote path contains a symbolic link; use the real directory and file path")
	case 44:
		return errors.New("remote file published but temporary link cleanup failed")
	}
	return fmt.Errorf("SSH exited with status %d without confirmed publication; check the remote destination before retrying", code)
}
