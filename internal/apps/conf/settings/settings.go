package settings

import (
	"dgs-toolbox/internal/config"
	"errors"
	"os"

	rcli "github.com/d0u9/rhumb/cli"
)

// Conf configures dgs conf export: where the generator root and its secrets
// are, and where the destination form opens. See
// rhumb docs/export.md#configuration.
type Conf struct {
	// Root is the directory holding one subdirectory per service. Empty means
	// the page opens with no root and asks for one.
	Root string `json:"root"`
	// Secrets is the directory a manifest's secrets file is named relative
	// to. Empty means a service naming a secrets file refuses to render.
	Secrets string `json:"secrets"`
	// Services is no longer a setting; a file that still has it is refused.
	Services removedServices `json:"services,omitzero"`
	// InstallRoot is no longer a setting; a file that still has it is refused.
	InstallRoot removedInstallRoot `json:"install_root,omitzero"`
	// LabelPrefix begins the systemd unit and launchd label a bundle
	// registers, <label_prefix>.<node>.<instance>. Empty means rhumb.
	LabelPrefix string `json:"label_prefix"`
	// Tool identifies bundle ownership in ctl, command shims and plist keys.
	// Empty means DefaultConfTool.
	Tool   string     `json:"tool"`
	Export ConfExport `json:"export"`
}

// ErrServicesRemoved answers a configuration that still names a directory of
// host definitions.
var ErrServicesRemoved = errors.New("services is no longer a setting; remove it: " + rcli.NoServicesDir)

type removedServices struct{}

func (*removedServices) UnmarshalJSON([]byte) error { return ErrServicesRemoved }

// ErrInstallRootRemoved answers a configuration that still says where bundles are
// installed.
var ErrInstallRootRemoved = errors.New("install_root is no longer a setting; remove it: " + rcli.NoInstallRoot)

type removedInstallRoot struct{}

func (*removedInstallRoot) UnmarshalJSON([]byte) error { return ErrInstallRootRemoved }

// ConfExport is where dgs conf export's destination form opens.
type ConfExport struct {
	// Dir is where the destination form opens, for a folder or an archive.
	// Empty means the home directory.
	Dir string `json:"dir"`
}

// ConfRoot and ConfSecrets are conf.root and conf.secrets, already expanded by
// LoadDir; ConfLabelPrefix is conf.label_prefix. These are empty until
// configured.
func (c View) ConfRoot() string        { return c.Conf.Root }
func (c View) ConfSecrets() string     { return c.Conf.Secrets }
func (c View) ConfLabelPrefix() string { return c.Conf.LabelPrefix }

// DefaultConfTool is conf.tool when it is empty: the executable that builds
// the bundles.
const DefaultConfTool = "dgs"

// ConfTool is conf.tool, else DefaultConfTool.
func (c View) ConfTool() string {
	if c.Conf.Tool == "" {
		return DefaultConfTool
	}
	return c.Conf.Tool
}

// ConfExportDir is where the destination form opens: conf.export.dir, or the
// home directory when it is empty.
func (c View) ConfExportDir() string {
	if c.Conf.Export.Dir != "" {
		return c.Conf.Export.Dir
	}
	home, _ := os.UserHomeDir()
	return home
}

func checkConf(c *Conf) error {
	return config.ExpandAll(map[string]*string{
		"root": &c.Root, "secrets": &c.Secrets,
		"export.dir": &c.Export.Dir,
	})
}

// Part is the configuration descriptor declared by this app.
var Part = config.NewPart("conf", func() Conf {
	return Conf{}
}, checkConf)

type View struct {
	config.Config
	Conf
}

func Of(global config.Config) View { return View{Config: global, Conf: Part.Get(global)} }
