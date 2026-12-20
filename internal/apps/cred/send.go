package cred

import (
	"context"
	"dgs-toolbox/internal/cred/vault"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"dgs-toolbox/internal/app"
	credsettings "dgs-toolbox/internal/apps/cred/settings"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/cred/identities"
	"dgs-toolbox/internal/cred/opened"
	"dgs-toolbox/internal/processgate"
)

const defaultSendMode = "0600"

type sendPlan struct {
	destination processgate.Destination
	mode        fs.FileMode
	force       bool
}

// NewSendPlan validates the remote file and mode before either interface sends data.
func NewSendPlan(target, permissions string, force bool) (sendPlan, error) {
	mode, err := strconv.ParseUint(permissions, 8, 9)
	if err != nil {
		return sendPlan{}, fmt.Errorf("permissions must be octal, from 0000 to 0777")
	}
	destination, err := processgate.ParseDestination(target)
	if err != nil {
		return sendPlan{}, err
	}
	return sendPlan{destination, fs.FileMode(mode), force}, nil
}

func (p sendPlan) publish(ctx context.Context, gate processgate.Publisher, data []byte) error {
	return gate.Publish(ctx, p.destination, data, p.mode, p.force)
}

func sendAction() app.Action {
	return app.Action{ID: "send", Args: 2, Usage: "<vault-file> <[user@]host:remote-path>",
		Description: "Decrypt a vault file in memory and send it over SSH.",
		Help:        "Send one vault-relative age file through OpenSSH using unlocked local identities. Specify the final remote filename. New directories use 0700. Existing files require --force.\nExample:\n  dgs cred send secret.age host-a:~/.ssh/key",
		Flags:       []app.Flag{{Name: "force", Kind: app.KindBool, Usage: "replace an existing regular file atomically"}, {Name: "mode", Default: defaultSendMode, Usage: "remote file permissions in octal"}},
		RunWithConfig: func(_ io.Reader, out io.Writer, _ io.Writer, args []string, flags app.Flags, global config.Config) error {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			return runSend(ctx, out, credsettings.Part.Path(global), args, flags, processgate.OpenSSH{})
		}}
}

func runSend(ctx context.Context, out io.Writer, configPath string, args []string, flags app.Flags, gate processgate.Publisher) error {
	plan, err := NewSendPlan(args[1], flags.String("mode"), flags.Bool("force"))
	if err != nil {
		return err
	}
	data, err := vaultPlaintext(configPath, args[0])
	if err != nil {
		return err
	}
	defer clear(data)
	err = plan.publish(ctx, gate, data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Sent %s (%04o)\n", plan.destination, plan.mode)
	return err
}

func vaultPlaintext(configPath, name string) ([]byte, error) {
	if !fs.ValidPath(name) || name == "." {
		return nil, fmt.Errorf("expected a vault-relative file")
	}
	settings, _, err := credsettings.LoadCredentials(configPath)
	if err != nil {
		return nil, err
	}
	if settings.Vault == "" {
		return nil, fmt.Errorf("no vault configured")
	}
	root, err := os.OpenRoot(settings.Vault)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("expected a regular vault file")
	}
	scan := identities.Discover(settings.Identities, identities.Options{})
	ids, err := scan.OpenUsable(nil)
	if err != nil {
		return nil, err
	}
	if len(ids) > 0 {
		var data []byte
		data, err = opened.Decrypt(file, ids, opened.DefaultMaxSize)
		if err == nil {
			return data, nil
		}
	} else {
		err = fmt.Errorf("no usable unlocked identities")
	}
	ring, _ := keyring(snapshot{scan: scan})
	report := vault.InspectReader(io.NewSectionReader(file, 0, info.Size()), ring)
	switch report.Status {
	case vault.NeedsPassphrase:
		return nil, fmt.Errorf("a matching identity is protected; use the vault TUI to unlock it")
	case vault.Passphrase:
		return nil, fmt.Errorf("this file requires a passphrase; use the vault TUI")
	}
	return nil, fmt.Errorf("decrypt vault file: %w", err)
}
