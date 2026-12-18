package cred

import (
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dgs-toolbox/internal/app"
	"dgs-toolbox/internal/processgate"
	"filippo.io/age"
)

type capturePublication struct {
	calls  int
	target string
	data   []byte
	mode   fs.FileMode
	force  bool
}

func (c *capturePublication) Publish(_ context.Context, d processgate.Destination, data []byte, mode fs.FileMode, force bool) error {
	*c = capturePublication{c.calls + 1, d.String(), bytes.Clone(data), mode, force}
	return nil
}

func TestSendVaultFile(t *testing.T) {
	root := t.TempDir()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	vault := filepath.Join(root, "vault")
	keys := filepath.Join(root, "keys")
	for _, dir := range []string{vault, keys} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path string, data []byte) {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(keys, "key.txt"), []byte(id.String()))
	config := filepath.Join(root, "config.json")
	settings, err := json.Marshal(map[string]any{"vault": vault, "identities": []string{keys}})
	if err != nil {
		t.Fatal(err)
	}
	write(config, settings)
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, id.Recipient())
	if err != nil {
		t.Fatal(err)
	}
	plain := []byte("synthetic\x00\xff\n")
	if _, err = w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err = w.Close(); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(vault, "secret.age"), buf.Bytes())
	write(filepath.Join(vault, "bad.age"), buf.Bytes()[:buf.Len()-1])
	write(filepath.Join(root, "outside"), buf.Bytes())
	if err = os.Symlink("../outside", filepath.Join(vault, "link")); err != nil {
		t.Fatal(err)
	}
	var capture capturePublication
	var output bytes.Buffer
	send := func(source string, opts map[string]any) error {
		return runSend(context.Background(), &output, config, []string{source, "alice@host-a:~/key"}, app.NewFlags(sendAction().Flags, opts), &capture)
	}
	for _, source := range []string{"bad.age", "link", "../outside", vault, "."} {
		if send(source, nil) == nil || capture.calls != 0 {
			t.Fatal(source)
		}
	}
	if send("secret.age", map[string]any{"mode": "4755"}) == nil || capture.calls != 0 {
		t.Fatal("special mode accepted")
	}
	if err = send("secret.age", nil); err != nil {
		t.Fatal(err)
	}
	if output.String() != "Sent alice@host-a:~/key (0600)\n" {
		t.Fatalf("unexpected CLI output %q", output.String())
	}
	if capture.mode != 0600 || capture.force || capture.target != "alice@host-a:~/key" || !bytes.Equal(capture.data, plain) {
		t.Fatal("wrong publication")
	}
	if err = send("secret.age", map[string]any{"mode": "0400", "force": true}); err != nil || !capture.force || capture.mode != 0400 {
		t.Fatal("wrong override", err)
	}
}

func TestSendPassphraseHint(t *testing.T) {
	f := newOpenFixture(t, "0")
	recipient, err := age.NewScryptRecipient("synthetic")
	if err != nil {
		t.Fatal(err)
	}
	recipient.SetWorkFactor(10)
	encryptTo(t, filepath.Join(f.vaultDir, "locked.age"), []byte("synthetic"), recipient)
	if _, err := vaultPlaintext(f.path, "locked.age"); err == nil || !strings.Contains(err.Error(), "vault TUI") {
		t.Fatal(err)
	}
}
