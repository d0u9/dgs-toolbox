package settings

import (
	"dgs-toolbox/internal/config"
	"os"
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
	// Services is the directory of deploy service definitions a bundle is
	// built from. Empty means no bundle of a host instance can be built.
	Services string `json:"services"`
	// InstallRoot is where a Linux host bundle whose instance names no
	// deploy.dir is installed, as <install_root>/<service>. Empty means
	// rhumb's default, /srv/rhumb.
	InstallRoot string `json:"install_root"`
	// LabelPrefix begins the systemd unit and launchd label a bundle
	// registers, <label_prefix>.<node>.<instance>. Empty means rhumb.
	LabelPrefix string `json:"label_prefix"`
	// Tool identifies bundle ownership in ctl, command shims and plist keys.
	// Empty means DefaultConfTool.
	Tool   string     `json:"tool"`
	Export ConfExport `json:"export"`
}

// ConfExport is where dgs conf export's destination form opens.
type ConfExport struct {
	// Dir is where the destination form opens, for a folder or an archive.
	// Empty means the home directory.
	Dir string `json:"dir"`
}

// ConfRoot, ConfSecrets, ConfServices and ConfInstallRoot are conf.root,
// conf.secrets, conf.services and conf.install_root, already expanded by
// LoadDir; ConfLabelPrefix is conf.label_prefix. These are empty until
// configured.
func (c View) ConfRoot() string        { return c.Conf.Root }
func (c View) ConfSecrets() string     { return c.Conf.Secrets }
func (c View) ConfServices() string    { return c.Conf.Services }
func (c View) ConfInstallRoot() string { return c.Conf.InstallRoot }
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
		"root": &c.Root, "secrets": &c.Secrets, "services": &c.Services,
		"install_root": &c.InstallRoot,
		"export.dir":   &c.Export.Dir,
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
