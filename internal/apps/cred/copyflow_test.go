package cred

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"
	"github.com/charmbracelet/x/ansi"

	"dgs-toolbox/internal/cred/seal"
)

func TestSavePostQuantumCopy(t *testing.T) {
	f := newOpenFixture(t, "0")
	root := filepath.Dir(f.path)
	hybrid, _ := age.GenerateHybridIdentity()
	nas, _ := age.GenerateX25519Identity()
	writeFile(t, filepath.Join(root, "keys", "pq.txt"), hybrid.String()+"\n", 0o600)
	folder := filepath.Join(root, "recipients")
	writeFile(t, filepath.Join(folder, "hosts", "laptop.json"), `{"keys":[{"public_key":"`+f.mine.Recipient().String()+`","description":"Old"},{"public_key":"`+hybrid.Recipient().String()+`","description":"New"}]}`, 0o644)
	writeFile(t, filepath.Join(folder, "hosts", "nas.json"), `{"keys":[{"public_key":"`+nas.Recipient().String()+`","description":"NAS"}]}`, 0o644)
	writeFile(t, f.path, `{"identities":["`+filepath.Join(root, "keys")+`"],"recipients":"`+folder+`","vault":"`+f.vaultDir+`","close_after":"0"}`, 0o600)
	source := filepath.Join(t.TempDir(), "secret.txt")
	writeFile(t, source, "the secret", 0o600)
	path := filepath.Join(f.vaultDir, "secret.txt.age")
	if _, err := seal.Seal(seal.Request{Source: source, Destination: path, Recipients: []seal.Recipient{
		{PublicKey: f.mine.Recipient().String(), Host: "laptop", Description: "Old"},
		{PublicKey: nas.Recipient().String(), Host: "nas", Description: "NAS"},
	}}); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)

	m := newVaultModel()
	m.path = f.path
	m = runVault(t, m)

	// Adding the new key in place is refused, and names the old ones.
	m = keys(t, m, "e", "j", "j", " ", "enter")
	if m.edit.stage != editRecipients || !strings.Contains(m.edit.err, "laptop · Old") || !strings.Contains(m.edit.err, "nas · NAS") {
		t.Fatalf("mixed: stage %d err %q", m.edit.stage, m.edit.err)
	}
	m = keys(t, m, "esc", "s")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "[x] New") || strings.Contains(view, "] Old") || !strings.Contains(view, "no keys") {
		t.Fatalf("picker:\n%s", view)
	}
	m = keys(t, m, "enter")
	// The name starts as the original's, which is taken.
	m = keys(t, m, "enter", "enter", "enter")
	if m.edit.stage != editDestination || !strings.Contains(m.edit.err, "already exists") {
		t.Fatalf("taken: stage %d err %q", m.edit.stage, m.edit.err)
	}
	m = keys(t, m, "up", "enter", "n", "e", "w", "enter", "enter")
	if m.edit.stage != editConfirm {
		t.Fatalf("stage %d err %q", m.edit.stage, m.edit.err)
	}
	dialog := strings.Join(strings.Fields(strings.ReplaceAll(ansi.Strip(m.edit.dialog.View(400)), "│", " ")), " ")
	for _, want := range []string{"as new/secret.txt.age?", "not the copy: nas · NAS", "new does not exist yet"} {
		if !strings.Contains(dialog, want) {
			t.Errorf("dialog lacks %q: %s", want, dialog)
		}
	}
	m = keys(t, m, "tab", "enter")
	if m.edit != nil {
		t.Fatalf("still open: %q", m.edit.err)
	}
	if !strings.Contains(m.notice, "Saved new/secret.txt.age for 1 key (verified)") {
		t.Errorf("notice %q", m.notice)
	}
	file, err := os.Open(filepath.Join(f.vaultDir, "new", "secret.txt.age"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if _, err := age.Decrypt(file, hybrid); err != nil {
		t.Error(err)
	}
	if after, _ := os.ReadFile(path); string(after) != string(before) {
		t.Error("the original changed")
	}
}
