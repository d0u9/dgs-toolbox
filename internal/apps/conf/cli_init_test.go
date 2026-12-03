package conf

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"dgs-toolbox/internal/config"
)

// TestInitActionSecretsFlag checks that --secrets chooses the secrets root
// the scaffold is written into, over the configured one.
func TestInitActionSecretsFlag(t *testing.T) {
	root := filepath.Join(t.TempDir(), "root")
	secrets := filepath.Join(t.TempDir(), "secrets")
	flags := map[string]any{"secrets": secrets}
	if err := initAction(nil, io.Discard, []string{root}, confFlags("init", flags), config.Config{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(secrets, "README.md")); err != nil {
		t.Fatalf("secrets root not scaffolded: %v", err)
	}
}
