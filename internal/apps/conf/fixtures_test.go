package conf

import (
	"bytes"
	confsettings "dgs-toolbox/internal/apps/conf/settings"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"dgs-toolbox/internal/config"

	"github.com/d0u9/rhumb/confgen"
	"github.com/d0u9/rhumb/derive"
	"github.com/d0u9/rhumb/engine"
	"github.com/d0u9/rhumb/inventory"
	"github.com/d0u9/rhumb/resolve"
	"gopkg.in/yaml.v3"
)

func configFor(root, secretsDir string) config.Config {
	var c config.Config
	confsettings.Part.Update(&c, func(part *confsettings.Conf) { part.Root = root })
	confsettings.Part.Update(&c, func(part *confsettings.Conf) { part.Secrets = secretsDir })
	return c
}

func examplesRoot(t *testing.T) (root, secretsDir string) {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("no caller information")
	}
	root = filepath.Join(filepath.Dir(file), "..", "..", "..", "examples", "conf")
	if _, err := os.Stat(root); err != nil {
		t.Fatalf("examples/conf: %v", err)
	}
	secretsDir = t.TempDir()

	var out bytes.Buffer
	if err := rhumbAction("secret", "sync")(strings.NewReader(""), &out, io.Discard, nil, rhumbTestFlags([]string{"secret", "sync"}, map[string]any{"yes": true}), configFor(root, secretsDir)); err != nil {
		t.Fatalf("secret sync: %v\n%s", err, out.String())
	}
	return root, secretsDir
}

func buildExportableRoot(t *testing.T) (root, secretsDir string) {
	t.Helper()
	root, secretsDir = buildRenderableRoot(t)

	writeFile(t, filepath.Join(root, "services", "quicproxy", "confgen.yaml"), `
template: templates/server.yaml.tmpl
defaults: document
output: config.yaml
auth: per-principal
`)
	writeFile(t, filepath.Join(root, "services", "quicproxy", "exports", "link", "confgen.yaml"), `
template: templates/link.tmpl
defaults: element
output: share.txt
`)
	writeFile(t, filepath.Join(root, "services", "quicproxy", "exports", "link", "templates", "link.tmpl"),
		"hysteria2://{{ (upstream).Address }}:{{ (upstream).Number }}\n")
	writeFile(t, filepath.Join(root, "users.yaml"), `
users:
  friend-a:
    username: yak
    devices: none
    access: [sfo]
`)
	writeFile(t, filepath.Join(root, "routes.yaml"), `
routes:
  sfo:
    hops: [srv/u-node-group-10:main]
`)
	writeFile(t, filepath.Join(root, "networks.yaml"), `
networks: [{name: internet}]
universal: internet
`)

	inv, err := inventory.Load(root)
	if err != nil {
		t.Fatalf("inventory.Load: %v", err)
	}
	confRoot, err := confgen.Load(root)
	if err != nil {
		t.Fatalf("confgen.Load: %v", err)
	}
	manifests := map[string]confgen.Manifest{}
	for _, svc := range confRoot.Services {
		manifests[svc.Name] = svc.Manifest
	}
	graph := resolve.Resolve(inv)
	model, err := derive.Derive(graph, manifests)
	if err != nil {
		t.Fatalf("derive.Derive: %v", err)
	}
	implied := engine.ImpliedSecrets(model)
	if err := engine.GenerateSecrets(secretsDir, implied, graph, manifests); err != nil {
		t.Fatalf("secretstore.Generate: %v", err)
	}

	return root, secretsDir
}

// writeTestHost declares new-format host facts without translating node syntax.
func writeTestHost(t *testing.T, root, id string, host inventory.Host) {
	t.Helper()
	path := filepath.Join(root, inventory.HostsFilename)
	doc := struct {
		Hosts map[string]inventory.Host `yaml:"hosts"`
	}{Hosts: map[string]inventory.Host{}}
	data, err := os.ReadFile(path)
	if err == nil {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	doc.Hosts[id] = host
	data, err = yaml.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, string(data))
}
