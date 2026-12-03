package apps

import (
	dgsapp "dgs-toolbox/internal/app"
	"dgs-toolbox/internal/apps/capture"
	"dgs-toolbox/internal/apps/conf"
	"dgs-toolbox/internal/apps/cred"
	"dgs-toolbox/internal/apps/demo"
	"dgs-toolbox/internal/apps/doc"
	"dgs-toolbox/internal/apps/geo"
	"dgs-toolbox/internal/apps/photo"
	"dgs-toolbox/internal/apps/plugins"
)

// All returns the complete toolbox app registry in display order.
func All() []dgsapp.App {
	return []dgsapp.App{demo.New(), capture.New(), photo.New(), doc.New(), geo.New(), cred.New(), conf.New(), plugins.New()}
}
