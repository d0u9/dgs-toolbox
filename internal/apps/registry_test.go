package apps

import (
	"testing"
)

func TestAppsDeclareTheirConfigurationPart(t *testing.T) {
	for _, app := range All() {
		if name := app.ConfigPart.Name(); name != "" && name != app.ID {
			t.Errorf("app %q registered part %q", app.ID, name)
		}
	}
}
