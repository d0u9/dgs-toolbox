// Package processgate owns approved external operations and their lifetimes.
package processgate

import (
	"context"
	"errors"
	"io"
	"os/exec"
)

// The type set is the exhaustive registry. Even a type embedding a registered
// operation cannot choose a program or override its arguments.
type operation interface {
	sshOperation | treeOperation | closeOperation | rsyncOperation | gitOperation | desktopOperation
	command() invocation
}

type invocation struct {
	program        string
	args           []string
	dir            string
	stdin          io.Reader
	stdout, stderr io.Writer
	detach         bool
}

// Run is the only process launch site. Detached desktop launchers are reaped
// asynchronously. Foreground operations retain their exit status.
func Run[T operation](ctx context.Context, op T) (int, error) {
	spec := op.command()
	cmd := exec.CommandContext(ctx, spec.program, spec.args...)
	cmd.Dir = spec.dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = spec.stdin, spec.stdout, spec.stderr
	if err := cmd.Start(); err != nil {
		return -1, err
	}
	if spec.detach {
		go func() { _ = cmd.Wait() }()
		return 0, nil
	}
	err := cmd.Wait()
	return cmd.ProcessState.ExitCode(), err
}

func unavailable(err error) bool {
	return errors.Is(err, exec.ErrNotFound)
}
