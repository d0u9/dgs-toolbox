// Package cred is the dgs cred command domain: age-encrypted credentials, the
// identities on this machine that open them, and the hosts they are encrypted
// for. Its design is in docs/apps/cred/.
package cred

import (
	dgsapp "dgs-toolbox/internal/app"
	credsettings "dgs-toolbox/internal/apps/cred/settings"
	"dgs-toolbox/internal/config"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the Credentials app definition. It opens a picker rather than a
// command directly, since the vault commands will join Keys.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  credsettings.Part.Deferred(),
		ID:          "cred",
		Help:        appHelp,
		Name:        "Credentials",
		Description: "age identities, recipients and encrypted files",
		Actions:     []dgsapp.Action{cryptAction("encrypt"), cryptAction("decrypt"), sendAction(), {ID: "key", Description: "List recipient hosts and groups.", Help: "List public recipients without opening a vault.\nExamples:\n  dgs cred key hosts\n  dgs cred key groups", Actions: []dgsapp.Action{listAction("hosts"), listAction("groups")}}},
		Commands: []dgsapp.Command{{
			ID:          "keys",
			Help:        keysHelp,
			Name:        "Keys",
			Description: "This machine's identities, and the hosts and groups in the recipient folder.",
			New: func() tea.Model {
				return newKeysModel()
			},
			NewWithConfig: func(global config.Config, _ *slog.Logger) tea.Model {
				m := newKeysModel()
				m.path = credsettings.Part.Path(global)
				return m
			},
		}, {
			ID:          "vault",
			Help:        vaultHelp,
			Name:        "Vault",
			Description: "The age files in a folder, and which this machine can open.",
			New: func() tea.Model {
				return newVaultModel()
			},
			NewWithConfig: func(global config.Config, _ *slog.Logger) tea.Model {
				m := newVaultModel()
				m.path = credsettings.Part.Path(global)
				return m
			},
		}},
	}
}
