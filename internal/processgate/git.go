package processgate

import (
	"bytes"
	"context"
	"errors"
	"strconv"
)

// GitCommand can only be populated by the approved constructors below.
type GitCommand struct{ args []string }
type gitOperation struct {
	GitCommand
	dir         string
	out, stderr *bytes.Buffer
}

func (op gitOperation) command() invocation {
	return invocation{program: "git", args: op.args, dir: op.dir, stdout: op.out, stderr: op.stderr}
}

var ErrGitUnavailable = errors.New("git unavailable")

func (c GitCommand) Name() string {
	if len(c.args) == 0 {
		return ""
	}
	return c.args[0]
}
func (c GitCommand) Execute(ctx context.Context, dir string) (string, string, error) {
	if len(c.args) == 0 {
		return "", "", errors.New("empty git operation")
	}
	var out, stderr bytes.Buffer
	_, err := Run(ctx, gitOperation{c, dir, &out, &stderr})
	if unavailable(err) {
		err = ErrGitUnavailable
	}
	return out.String(), stderr.String(), err
}
func GitRoot() GitCommand           { return GitCommand{[]string{"rev-parse", "--show-toplevel"}} }
func GitBranch() GitCommand         { return GitCommand{[]string{"rev-parse", "--abbrev-ref", "HEAD"}} }
func GitSymbolicBranch() GitCommand { return GitCommand{[]string{"symbolic-ref", "--short", "HEAD"}} }
func GitUpstream() GitCommand {
	return GitCommand{[]string{"rev-parse", "--abbrev-ref", "@{upstream}"}}
}
func GitCounts() GitCommand {
	return GitCommand{[]string{"rev-list", "--left-right", "--count", "@{upstream}...HEAD"}}
}
func GitRemotes() GitCommand            { return GitCommand{[]string{"remote"}} }
func GitStatus() GitCommand             { return GitCommand{[]string{"status", "--porcelain=v1", "-z"}} }
func GitFetch(remote string) GitCommand { return GitCommand{[]string{"fetch", "--", remote}} }
func GitLog(limit int) GitCommand {
	return GitCommand{[]string{"log", "--max-count=" + strconv.Itoa(limit), "--format=%h%x00%s", "HEAD..@{upstream}"}}
}
func GitIncoming() GitCommand {
	return GitCommand{[]string{"diff", "--name-status", "-z", "HEAD..@{upstream}"}}
}
func GitFastForward() GitCommand          { return GitCommand{[]string{"merge", "--ff-only", "@{upstream}"}} }
func GitStageAll() GitCommand             { return GitCommand{[]string{"add", "-A", "--", "."}} }
func GitStaged() GitCommand               { return GitCommand{[]string{"diff", "--cached", "--name-only", "-z"}} }
func GitCommit(message string) GitCommand { return GitCommand{[]string{"commit", "-m", message}} }
func GitShortHead() GitCommand            { return GitCommand{[]string{"rev-parse", "--short", "HEAD"}} }
func GitPush(remote, branch string, upstream bool) GitCommand {
	args := []string{"push"}
	if upstream {
		args = append(args, "--set-upstream")
	}
	return GitCommand{append(args, "--", remote, branch)}
}
