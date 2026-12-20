package doc

import (
	docsettings "dgs-toolbox/internal/apps/doc/settings"
	"fmt"
	"io"
	"os"
	"time"

	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/config"
	"dgs-toolbox/internal/doc/tree"
)

// initAction makes a folder a doc tree: the marker, and the example Template
// when there is none. Nothing else in the folder is touched.
func initAction(_ io.Reader, out io.Writer, _ io.Writer, args []string, flags dgsapp.Flags, global config.Config) error {
	root := docsettings.Of(global).DocRoot()
	if len(args) > 0 {
		root = args[0]
	}
	if root == "" {
		wd, err := os.Getwd()
		if err != nil {
			return err
		}
		root = wd
	}
	outlines := 1
	switch flags.String("outlines") {
	case "", tree.OutlinesPaths:
	case tree.OutlinesFolders:
		outlines = 2
	default:
		return fmt.Errorf("--outlines must be %s or %s", tree.OutlinesPaths, tree.OutlinesFolders)
	}
	if err := tree.InitWithOptions(root, time.Now(), flags.String("layout"), outlines, func(path string) { fmt.Fprintf(out, "wrote  %s\n", path) }); err != nil {
		return err
	}
	if flags.String("layout") == "in-place" {
		fmt.Fprintf(out, "\n%s is an in-place doc tree. Browse and import PDFs or images with `dgs doc`.\n", root)
		return nil
	}
	fmt.Fprintf(out, "\n%s is a doc tree now. Nothing else in it was touched.\nImport PDFs with `dgs doc`.\n", root)
	return nil
}
