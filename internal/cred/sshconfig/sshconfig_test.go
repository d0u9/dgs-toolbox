package sshconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIncludePathExpansion(t *testing.T) {
	home := t.TempDir()
	for input, want := range map[string]string{
		"~":               home,
		"~/config":        filepath.Join(home, "config"),
		"~alice/config":   filepath.Join("~alice", "config"),
		"draft/../config": "config",
	} {
		if got := expand(input, home); got != want {
			t.Errorf("expand(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestBlock(t *testing.T) {
	h := Host{Alias: "server1", HostName: "203.0.113.10", User: "root", Port: "2222", IdentityFile: "~/.ssh/keys/server1"}
	if err := h.Check(); err != nil {
		t.Fatal(err)
	}
	want := "Host server1\n    HostName 203.0.113.10\n    User root\n    Port 2222\n    IdentityFile ~/.ssh/keys/server1\n    IdentitiesOnly yes\n    ControlMaster no\n    ControlPath none\n"
	if got := h.Block(); got != want {
		t.Errorf("block:\n%s", got)
	}
	short := Host{Alias: "web", HostName: "example.com", IdentityFile: "/k"}.Block()
	if strings.Contains(short, "User") || strings.Contains(short, "Port") {
		t.Errorf("empty fields written:\n%s", short)
	}
	all := Host{Alias: "app", HostName: "h", IdentityFile: "/k", ProxyJump: "bastion", Multiplex: true, KeepAlive: true, ForwardAgent: true, Compression: true, TrueColor: true}.Block()
	for _, line := range []string{"ProxyJump bastion", "ControlMaster auto", "ControlPath ~/.ssh/cm-%C", "ControlPersist 10m", "ServerAliveInterval 60", "ServerAliveCountMax 3", "ForwardAgent yes", "Compression yes", "SetEnv COLORTERM=truecolor"} {
		if !strings.Contains(all, "    "+line+"\n") {
			t.Errorf("missing %q:\n%s", line, all)
		}
	}
	for _, opt := range []string{"ProxyJump", "ControlMaster auto", "ControlPersist", "ServerAlive", "ForwardAgent", "Compression", "SetEnv"} {
		if strings.Contains(short, opt) {
			t.Errorf("unchosen %s written:\n%s", opt, short)
		}
	}
	proxied := Host{Alias: "app", HostName: "h", IdentityFile: "/k", ProxyCommand: `ssh gateway nc -X 5 -x 127.0.0.1:1080 "%h" %p`}
	if err := proxied.Check(); err != nil {
		t.Errorf("proxy command refused: %v", err)
	}
	if got := proxied.Block(); !strings.Contains(got, "    ProxyCommand ssh gateway nc -X 5 -x 127.0.0.1:1080 \"%h\" %p\n") {
		t.Errorf("proxy command not written as given:\n%s", got)
	}
	if strings.Contains(short, "ProxyCommand") {
		t.Errorf("unchosen ProxyCommand written:\n%s", short)
	}
	for name, bad := range map[string]Host{
		"proxyline": {Alias: "a", HostName: "h", ProxyCommand: "nc %h %p\n    User x"},
		"proxyboth": {Alias: "a", HostName: "h", ProxyJump: "j", ProxyCommand: "nc %h %p"},
		"jump":      {Alias: "a", HostName: "h", ProxyJump: "a b"},
		"newline":   {Alias: "a", HostName: "h", ProxyJump: "j\n    ProxyCommand x"},
		"return":    {Alias: "a", HostName: "h\rx"},
		"userline":  {Alias: "a", HostName: "h", User: "u\nx"},
		"alias":     {Alias: ".hidden", HostName: "h"},
		"spaces":    {Alias: "a b", HostName: "h"},
		"hostname":  {Alias: "a"},
		"quote":     {Alias: "a", HostName: `h"x`},
		"port":      {Alias: "a", HostName: "h", Port: "70000"},
	} {
		if bad.Check() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestIncludes(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, ".ssh", "config")
	if ok, err := Includes(path, IncludePattern, home); ok || err != nil {
		t.Errorf("missing file: %v %v", ok, err)
	}
	os.MkdirAll(filepath.Dir(path), 0o700)
	for body, want := range map[string]bool{
		"Host a\n  User b\n":                             false,
		"include ~/.ssh/config.d/*\n":                    true,
		"Include=" + home + "/.ssh/config.d/*\n":         true,
		"Include ~/.ssh/other/* \"~/.ssh/config.d/*\"\n": true,
		"# Include ~/.ssh/config.d/*\n":                  false,
	} {
		os.WriteFile(path, []byte(body), 0o600)
		if ok, _ := Includes(path, IncludePattern, home); ok != want {
			t.Errorf("%q: %v", body, ok)
		}
	}
}

func TestWithInclude(t *testing.T) {
	if got := string(WithInclude(nil, IncludePattern)); got != "Include ~/.ssh/config.d/*\n" {
		t.Errorf("empty: %q", got)
	}
	if got := string(WithInclude([]byte("Host a\n"), IncludePattern)); got != "Include ~/.ssh/config.d/*\n\nHost a\n" {
		t.Errorf("prepend: %q", got)
	}
}
