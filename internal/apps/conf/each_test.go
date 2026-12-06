package conf

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReportIncludesEachOutputConflict(t *testing.T) {
	root, secrets := conflictCheckRoot(t, `id: node-1
host: host-b
instances:
  - id: app-a
    service: example
    values: {sites: {alpha: {}}}
`)
	writeFile(t, filepath.Join(root, "services/example/confgen.yaml"), `auth: none
defaults: document
files:
  - {template: templates/example.tmpl, each: sites, output: 'sites/{key}.conf'}
  - {template: templates/example.tmpl, output: sites/alpha.conf}
`)
	var out bytes.Buffer
	err := writeCheckReport(&out, configFor(root, secrets))
	for _, want := range []string{"node-1/app-a", `output "sites/alpha.conf" is written twice`} {
		if err == nil || !strings.Contains(out.String(), want) {
			t.Fatalf("check error = %v, report = %q, want %q", err, &out, want)
		}
	}
}
