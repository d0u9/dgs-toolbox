package conf

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

// dgs conf dns passes --domain through to rhumb, which refuses one that is
// not a DNS name.
func TestDNSAction_PassesDomainThrough(t *testing.T) {
	root, secrets := buildExportableRoot(t)
	g := configFor(root, secrets)
	run := rhumbAction("dns")
	var out bytes.Buffer
	err := run(nil, &out, io.Discard, []string{"internet"}, rhumbTestFlags([]string{"dns"}, map[string]any{"domain": "not a domain"}), g)
	if err == nil || !strings.Contains(err.Error(), "invalid DNS domain") {
		t.Fatalf("err = %v, want the domain refused", err)
	}
}
