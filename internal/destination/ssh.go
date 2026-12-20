package destination

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	rcli "github.com/d0u9/rhumb/cli"
	"github.com/d0u9/rhumb/engine"

	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/processgate"
)

type ssh struct {
	root      processgate.Destination
	transport *processgate.Rsync
}

func openSSH(raw string) (rcli.Destination, bool, error) {
	if !qualified(raw) || strings.Contains(raw, "://") {
		return nil, false, nil
	}
	root, err := processgate.ParseDestination(strings.TrimSuffix(raw, "/"))
	if err != nil {
		return nil, true, err
	}
	return ssh{root: root, transport: new(processgate.Rsync)}, true, nil
}

func (d ssh) Close() { d.transport.Close() }

func (d ssh) Existing(files []engine.File) ([]string, error) {
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = filepath.ToSlash(f.Path)
	}
	_, existing, err := d.inspect(names, "", "")
	return existing, err
}

func (d ssh) inspect(names []string, marker, ownership string) ([]processgate.Snapshot, []string, error) {
	states, err := d.transport.Inspect(context.Background(), d.root, names, marker, ownership)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", d.root, err)
	}
	var existing []string
	for i, state := range states {
		if state.Exists() {
			existing = append(existing, names[i])
		}
	}
	return states, existing, nil
}

func (d ssh) WriteFiles(ctx context.Context, files []engine.File, overwrite bool) error {
	out := make([]processgate.File, len(files))
	for i, f := range files {
		out[i] = processgate.File{Name: filepath.ToSlash(f.Path), Data: f.Bytes, Mode: f.Mode()}
	}
	return d.transport.PublishFiles(ctx, d.root, out, overwrite)
}

func (d ssh) Plan(dirs []string, marker, ownership string) (rcli.Plan, error) {
	states, _, err := d.inspect(dirs, marker, ownership)
	if err != nil {
		return rcli.Plan{}, err
	}
	var existing []string
	for i, state := range states {
		if state.Marker() != nil {
			existing = append(existing, dirs[i])
		}
	}
	plan := rcli.Plan{Existing: existing, Staged: true}
	plan.Publish = func(ctx context.Context, build rcli.Build) (err error) {
		root, err := os.MkdirTemp("", "dgs-export-")
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, os.RemoveAll(root)) }()
		// Let the original builder validate the previous identity, without
		// executing or copying unrelated remote files.
		for i, s := range states {
			if data := s.Ownership(); data != nil {
				if err := atomicfile.Create(filepath.Join(root, dirs[i], ownership), data, 0700, atomicfile.Options{Mode: 0600, Durability: atomicfile.Cache}); err != nil {
					return err
				}
			}
			if data := s.Marker(); data != nil {
				if err := atomicfile.Create(filepath.Join(root, dirs[i], marker), data, 0700, atomicfile.Options{Durability: atomicfile.Cache}); err != nil {
					return err
				}
			}
		}
		managed, err := build(root)
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		return d.transport.PublishTrees(ctx, d.root, states, root, managed)
	}
	return plan, nil
}
