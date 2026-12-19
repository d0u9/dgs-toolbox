package processgate

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"dgs-toolbox/internal/atomicfile"
)

type rsyncOperation struct {
	dest                        Destination
	root, stage, basis, options string
}

func (op rsyncOperation) command() invocation {
	args := []string{"-s", "--recursive", "--perms", "--checksum", "--rsh=ssh " + sshOptions + " " + op.options}
	if op.basis != "" {
		args = append(args, "--copy-dest="+op.basis)
	}
	// Prefix relative paths so neither a colon nor a dash changes rsync's mode.
	remote := strings.TrimPrefix(op.stage, "~/")
	if !path.IsAbs(remote) {
		remote = "./" + remote
	}
	args = append(args, "--", op.root+string(filepath.Separator), op.dest.target+":"+remote+"/new/")
	return invocation{program: "rsync", args: args, stderr: os.Stderr}
}

// File is one file to publish. An empty name is the destination itself.
type File struct {
	Name string // slash-separated
	Data []byte
	Mode fs.FileMode
}

// abortTimeout bounds the cleanup of a stage after a failure or an interrupt.
const abortTimeout = 30 * time.Second

// PublishFiles sends one private tree even when the export has many files.
func (r *Rsync) PublishFiles(ctx context.Context, d Destination, files []File, force bool) (err error) {
	if len(files) == 0 {
		return nil
	}
	root, err := os.MkdirTemp("", "dgs-rsync-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(root)) }()
	var manifest strings.Builder
	fmt.Fprintln(&manifest, force)
	for _, f := range files {
		name := f.Name
		if _, err := d.member(name, len(files)); err != nil {
			return err
		}
		local := name
		if name == "" {
			local = path.Base(d.name)
		}
		if !filepath.IsLocal(local) {
			return errors.New("invalid export filename")
		}
		if err := atomicfile.Create(filepath.Join(root, local), f.Data, 0700, atomicfile.Options{Mode: f.Mode, Durability: atomicfile.Cache}); err != nil {
			return err
		}
		fmt.Fprintf(&manifest, "entry\n%s\n%04o\n%x\n", name, f.Mode, sha256.Sum256(f.Data))
	}
	return r.transfer(ctx, d, "", root, files[0].Name == "", manifest.String())
}

func (r *Rsync) transfer(ctx context.Context, d Destination, marker, root string, singleFile bool, manifest string) error {
	if err := r.open(d); err != nil {
		return err
	}
	basis := "../../" + path.Base(d.name)
	if singleFile {
		basis = "../.."
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return err
	}
	token := ".dgs-" + rand.Text()
	stage := path.Join(path.Dir(d.name), token)
	control := func(ctx context.Context, action, body string) error {
		input := fmt.Sprintf("%s\n%s\n%s\n%s\n%s", d.name, marker, action, token, body)
		var reply probeResponse
		code, err := Run(ctx, treeOperation{dest: d, options: r.options(), input: strings.NewReader(input), output: &reply})
		if action == "stage" && strings.HasPrefix(reply.data.String(), "missing\n") {
			basis = ""
		}
		return errors.Join(err, receiverResult(code, reply.data.String()))
	}
	if err := control(ctx, "stage", ""); err != nil {
		return err
	}
	if _, err := Run(ctx, rsyncOperation{d, absolute, stage, basis, r.options()}); err != nil {
		// An interrupt must still remove the remote plaintext stage.
		cleanup, stop := context.WithTimeout(context.WithoutCancel(ctx), abortTimeout)
		defer stop()
		return errors.Join(fmt.Errorf("rsync to %s failed: %w", d, err), control(cleanup, "abort", ""))
	}
	return control(ctx, "publish", manifest+"done\n")
}
