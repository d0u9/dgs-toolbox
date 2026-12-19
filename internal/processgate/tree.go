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
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

//go:embed tree.sh
var treeReceiver string

type treeOperation struct {
	dest    Destination
	input   io.Reader
	output  io.Writer
	options string
}

// closeOperation ends the control connection that one export shared.
type closeOperation struct {
	dest   Destination
	socket string
}

func (op closeOperation) command() invocation {
	return invocation{program: "ssh", args: []string{"-S", op.socket, "-O", "exit", "--", op.dest.target}}
}

func (op treeOperation) command() invocation {
	args := append(strings.Fields(op.options), sshArguments(op.dest.target, treeReceiver)...)
	return invocation{program: "ssh", args: args, stdin: op.input, stdout: op.output, stderr: os.Stderr}
}

// Child keeps the validated SSH authority. Never clean traversal out of input.
func (d Destination) Child(name string) (Destination, error) {
	if d == (Destination{}) || !fs.ValidPath(name) || name == "." {
		return Destination{}, errors.New("invalid remote child")
	}
	return ParseDestination(d.String() + "/" + name)
}

// Snapshot binds the inspected marker to its destination for conditional publication.
type Snapshot struct {
	dest      Destination
	marker    string
	ownership string
	previous  []byte
	state     string
	content   []byte
	relative  string
}

func (s Snapshot) Exists() bool      { return s.state == "exists" || s.state == "marked" }
func (s Snapshot) Ownership() []byte { return bytes.Clone(s.previous) }
func (s Snapshot) Marker() []byte    { return bytes.Clone(s.content) }

var component = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)

type probeResponse struct{ data bytes.Buffer }

func (r *probeResponse) Write(p []byte) (int, error) {
	// Limit untrusted metadata, including any login banner.
	const maxMetadata = 8 << 20
	if len(p) > maxMetadata-r.data.Len() {
		return 0, errors.New("remote metadata too large")
	}
	return r.data.Write(p)
}

// Inspect probes the complete selection without creating remote directories.
func (r *Rsync) Inspect(ctx context.Context, d Destination, names []string, marker, ownership string) ([]Snapshot, error) {
	if marker != "" && !component.MatchString(marker) || ownership != "" && (marker == "" || ownership == marker || !component.MatchString(strings.TrimPrefix(ownership, "."))) {
		return nil, errors.New("invalid remote inspection")
	}
	if len(names) == 0 {
		return nil, nil
	}
	if err := r.open(d); err != nil {
		return nil, err
	}
	var request strings.Builder
	fmt.Fprintf(&request, "%s\n%s\nprobe\n%s\n", d.name, marker, ownership)
	states := make([]Snapshot, len(names))
	for i, name := range names {
		dest, err := d.member(name, len(names))
		if err != nil {
			return nil, err
		}
		states[i].dest = dest
		fmt.Fprintln(&request, dest.name)
	}
	var reply probeResponse
	code, err := Run(ctx, treeOperation{dest: d, options: r.options(), input: strings.NewReader(request.String()), output: &reply})
	if code != 0 {
		return nil, errors.Join(err, receiverResult(code, ""))
	}
	if err != nil {
		return nil, err
	}
	data := reply.data.Bytes()
	for i, name := range names {
		record, rest, ok := bytes.Cut(data, []byte{0})
		if !ok {
			return nil, errors.New("truncated SSH inspection")
		}
		states[i], err = parseSnapshot(states[i].dest, marker, record)
		if err != nil {
			return nil, err
		}
		if ownership != "" {
			record, rest, ok = bytes.Cut(rest, []byte{0})
			if !ok {
				return nil, errors.New("truncated SSH ownership record")
			}
			prior, err := parseSnapshot(states[i].dest, ownership, record)
			if err != nil {
				return nil, err
			}
			states[i].ownership = ownership
			states[i].previous = prior.content
		}
		states[i].relative = name
		data = rest
	}
	if len(data) != 0 {
		return nil, errors.New("unexpected SSH inspection data")
	}
	return states, nil
}

func (d Destination) member(name string, count int) (Destination, error) {
	if name == "" && count == 1 {
		return d, nil
	}
	return d.Child(name)
}

func parseSnapshot(d Destination, marker string, reply []byte) (Snapshot, error) {
	state, data, ok := bytes.Cut(reply, []byte("\n"))
	marked := string(state) == "marked" && marker != ""
	if !ok || !marked && (len(data) != 0 || !slices.Contains([]string{"missing", "exists"}, string(state))) {
		return Snapshot{}, errors.New("unexpected SSH inspection response")
	}
	if !marked {
		data = nil
	}
	return Snapshot{dest: d, marker: marker, state: string(state), content: data}, nil
}

func (s Snapshot) header(managed []string) (string, error) {
	if s.dest == (Destination{}) || s.marker == "" || !slices.Contains(managed, s.marker) {
		return "", errors.New("missing remote tree identity")
	}
	nested := slices.Contains(managed, s.ownership) && s.ownership != ""
	if !nested && s.previous != nil {
		return "", errors.New("unexpected remote ownership file")
	}
	for i, name := range managed {
		valid := component.MatchString(name)
		if nested {
			valid = CheckPath(name) == nil && fs.ValidPath(name)
		}
		if !valid || slices.Contains(managed[:i], name) {
			return "", fmt.Errorf("invalid managed entry %q", name)
		}
	}
	expected := s.state
	if expected == "marked" {
		expected = fmt.Sprintf("%x", sha256.Sum256(s.content))
	}
	ownership, previous := "", "missing"
	if nested {
		ownership = s.ownership
		if s.previous != nil {
			previous = fmt.Sprintf("%x", sha256.Sum256(s.previous))
		}
	}
	return fmt.Sprintf("%s\n%s\n%s\n%s\n\n", expected, ownership, previous, strings.Join(managed, "\n")), nil
}

// PublishTrees checks each build against its own inspected identity.
func (r *Rsync) PublishTrees(ctx context.Context, d Destination, states []Snapshot, root string, managed map[string][]string) error {
	if len(states) == 0 {
		return errors.New("empty tree export")
	}
	var manifest strings.Builder
	for _, s := range states {
		dest, err := d.member(s.relative, len(states))
		if err != nil || dest != s.dest || s.marker != states[0].marker {
			return errors.New("invalid tree destination")
		}
		fmt.Fprintln(&manifest, "entry")
		fmt.Fprintln(&manifest, s.relative)
		if err := s.appendTree(&manifest, filepath.Join(root, s.relative), managed[s.relative]); err != nil {
			return err
		}
	}
	return r.transfer(ctx, d, states[0].marker, root, false, manifest.String())
}

func (s Snapshot) appendTree(manifest *strings.Builder, root string, managed []string) error {
	header, err := s.header(managed)
	if err != nil {
		return err
	}
	tree := os.DirFS(root)
	if info, err := fs.Stat(tree, s.marker); err != nil || !info.Mode().IsRegular() {
		return errors.New("missing tree marker")
	}
	manifest.WriteString(header)
	err = fs.WalkDir(tree, ".", func(name string, e fs.DirEntry, err error) error {
		if err != nil || name == "." {
			return err
		}
		top, _, _ := strings.Cut(name, "/")
		owned := slices.Contains(managed, top)
		if s.ownership != "" && slices.Contains(managed, s.ownership) {
			owned = e.IsDir() || slices.Contains(managed, name)
		}
		if !owned || CheckPath(name) != nil || !fs.ValidPath(name) {
			return fmt.Errorf("unexpected tree entry %q", name)
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		if info.IsDir() {
			fmt.Fprintf(manifest, "dir\n%04o\n%s\n", info.Mode().Perm(), name)
			return nil
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsupported tree entry %q", name)
		}
		f, err := tree.Open(name)
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, f)
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		fmt.Fprintf(manifest, "%x\n%04o\n%s\n", h.Sum(nil), info.Mode().Perm(), name)
		return nil
	})
	if err != nil {
		return err
	}
	manifest.WriteString("end\n")
	return nil
}
