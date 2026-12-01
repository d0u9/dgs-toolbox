package conf

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/d0u9/rhumb/engine"
)

func TestInspectShowsRouteOrigin(t *testing.T) {
	root := t.TempDir()
	for path, contents := range map[string]string{
		"hosts.yaml":                            "hosts: {host-b: {endpoints: {internet: {address: 192.0.2.20}}}}\n",
		"networks.yaml":                         "networks: [{name: internet}]\nuniversal: internet\n",
		"nodes/host-a.yaml":                     "id: host-a\ninstances: [{id: monitor-01, service: example-monitor}]\n",
		"nodes/host-b.yaml":                     "id: host-b\nhost: host-b\ninstances: [{id: gate-01, service: example-gate, ports: {web: 443}}]\n",
		"services/example-monitor/confgen.yaml": "auth: none\n",
		"services/example-gate/confgen.yaml":    "auth: per-principal\n",
		"routes.yaml":                           "routes:\n  push-monitor:\n    hops: [host-a/monitor-01, host-b/gate-01:web]\n",
	} {
		writeFile(t, filepath.Join(root, path), contents)
	}
	loaded, err := engine.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	monitor, err := renderInstanceDetail(loaded, "host-a/monitor-01")
	if err != nil || !strings.Contains(monitor, "route-origin push-monitor") {
		t.Fatalf("monitor detail = %q, err = %v", monitor, err)
	}
	port, err := renderPortDetail(loaded, "host-b/gate-01/web")
	if err != nil || !strings.Contains(port, "route-origin push-monitor") || !strings.Contains(port, "host-a-monitor-01") {
		t.Fatalf("port detail = %q, err = %v", port, err)
	}
}
