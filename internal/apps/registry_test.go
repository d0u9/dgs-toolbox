package apps

import (
	"testing"

	"dgs-toolbox/internal/config"
)

func TestAppsDeclareTheirConfigurationPart(t *testing.T) {
	for _, app := range All() {
		if hasPart := config.HasPart(app.ID); hasPart == app.NoConfigPart {
			t.Errorf("app %q: configuration part registered = %t, declares no part = %t", app.ID, hasPart, app.NoConfigPart)
		}
	}
}
