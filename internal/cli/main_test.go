package cli

import (
	"os"
	"testing"

	"dgs-toolbox/internal/config"
)

// The tests run commands as a user would, and must not read the configuration
// of whoever runs them.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "dgs-cli-config-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv(config.EnvPath, dir); err != nil {
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
