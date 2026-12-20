package photo

import (
	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps/photo/postprocess"
	photosettings "dgs-toolbox/internal/apps/photo/settings"
	"dgs-toolbox/internal/config"
	"log/slog"

	tea "github.com/charmbracelet/bubbletea"
)

// New returns the Photo app definition. It contains no Bubble Tea program of
// its own, so the same app can be embedded in the toolbox or launched alone.
func New() dgsapp.App {
	return dgsapp.App{
		ConfigPart:  photosettings.Part.Registration(),
		ID:          "photo",
		Help:        appHelp,
		Name:        "Photo",
		Description: "Photo tools",
		Commands: []dgsapp.Command{
			{
				ID:          "import",
				Help:        importHelp,
				Name:        "Import",
				Description: "Import photos with independently verified publication.",
				New: func() tea.Model {
					return newImportModel()
				},
				NewWithConfig: func(global config.Config, _ *slog.Logger) tea.Model {
					source, destinations := photosettings.Of(global).PhotoImportPaths()
					return newImportModelWithSettings(photosettings.Of(global).PhotoImportStateFile(), source, destinations...).(importModel).withProfiles(global)
				},
			},
			{
				ID:          "encode",
				Name:        "Encode",
				Description: "Encode photos as JPEG with verified publication.",
				Help:        encodeHelp,
				New: func() tea.Model {
					return newEncodeModel(photosettings.Part.Get(config.Default()).Encode)
				},
				NewWithConfig: func(global config.Config, _ *slog.Logger) tea.Model {
					return newEncodeModel(photosettings.Part.Get(global).Encode)
				},
			},
		},
		Actions: []dgsapp.Action{
			{
				ID: "import", Help: importHelp, Usage: "[<source>]", MaxArgs: 1, // no source with --profile
				Description: "Import originals into independently verified destinations.",
				Flags: []dgsapp.Flag{
					{Name: "profile", Bare: listProfiles, Usage: "run a profile from photo/config.json: its source, destinations and settings; alone, list them"},
					{Name: "dest", Kind: dgsapp.KindList, Usage: "destination directory; repeat for each copy"},
					{Name: "move", Kind: dgsapp.KindBool, Usage: "delete each source only after every destination verifies it"},
					{Name: "incremental", Kind: dgsapp.KindBool, Default: true, Usage: "find existing copies by size and SHA-256 in each destination"},
					{Name: "duplicates", Default: "skip", Usage: "name conflict policy: skip or keep-both"},
					{Name: "workers", Kind: dgsapp.KindInt, Default: 1, Usage: "whole-file workers per destination (1–8)"},
					{Name: "ext", Kind: dgsapp.KindList, Usage: "include this extension (e.g. JPG); repeat to select several; default all regular files"},
					{Name: "range", Usage: "only shots taken in this capture-day range: YYYYMMDD-YYYYMMDD, -YYYYMMDD or YYYYMMDD-"},
					{Name: "organize", Kind: dgsapp.KindBool, Usage: "organize imported JPG/RAW into YYYYMMDD folders"},
					{Name: "allow-check-rename", Kind: dgsapp.KindBool, Usage: "on SMB and other mounts without exclusive rename, publish by checking then renaming; locks each destination"},
					{Name: "dry-run", Shorthand: "n", Kind: dgsapp.KindBool, Usage: "preview selected files and destination inventories without writing or deleting"},
					{Name: "delete-state", Kind: dgsapp.KindBool, Usage: "delete destination state after full success; retain unfinished batches"},
				},
				RunWithConfig: importDirectories,
			},
			{
				ID:          "organize",
				Help:        actionHelp["organize"],
				Usage:       "<folder>",
				Description: "Move photos in a folder into capture-date folders (YYYYMMDD by default).",
				Args:        1,
				Flags: []dgsapp.Flag{
					{Name: "yes", Shorthand: "y", Kind: dgsapp.KindBool, Usage: "move into date folders that already exist without asking"},
					{Name: "dry-run", Shorthand: "n", Kind: dgsapp.KindBool, Usage: "show where each photo would go without moving anything"},
					{Name: "recursive", Shorthand: "r", Kind: dgsapp.KindBool, Usage: "also organize photos in subfolders (hidden folders are skipped)"},
					{Name: "format", Default: postprocess.DefaultLayout, Usage: "date folder format from YYYY, MM, DD, - _ . and / (e.g. YYYY/MM/DD)"},
					{Name: "dest", Usage: "create date folders under this directory instead of <folder>"},
				},
				Run: organizeFolder,
			},
		},
	}
}
