package seal

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"dgs-toolbox/internal/cred/record"
	"dgs-toolbox/internal/cred/vault"
)

func TestCheckRecipients(t *testing.T) {
	classic, _ := age.GenerateX25519Identity()
	hybrid, _ := age.GenerateHybridIdentity()
	other, _ := age.GenerateHybridIdentity()
	old := Recipient{PublicKey: classic.Recipient().String(), Host: "nas", Description: "Main"}
	ssh := Recipient{PublicKey: "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIGPKT9wRUnuVcxCCHhAKX3KAkU2b1EJaFuYWJIbPYNKW", Host: "vps"}
	pq := Recipient{PublicKey: hybrid.Recipient().String(), Host: "laptop"}
	pq2 := Recipient{PublicKey: other.Recipient().String()}
	for name, keys := range map[string][]Recipient{"classic": {old, ssh}, "post-quantum": {pq, pq2}} {
		if err := CheckRecipients(keys); err != nil {
			t.Errorf("%s refused: %v", name, err)
		}
	}
	for _, keys := range [][]Recipient{{pq, old}, {old, pq}, {pq, pq2, old}} {
		if err := CheckRecipients(keys); err == nil || !strings.Contains(err.Error(), "nas · Main") || strings.Contains(err.Error(), "laptop") {
			t.Errorf("mixed: %v", err)
		}
	}
	if err := CheckRecipients([]Recipient{pq, ssh}); err == nil || !strings.Contains(err.Error(), "vps (ssh-ed25519)") {
		t.Errorf("mixed with SSH: %v", err)
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "a")
	os.WriteFile(source, []byte("x"), 0o600)
	if _, err := Seal(Request{Source: source, Destination: source + ".age", Recipients: []Recipient{pq, old}}); err == nil {
		t.Error("sealed to mixed keys")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestCopy(t *testing.T) {
	classic, _ := age.GenerateX25519Identity()
	hybrid, _ := age.GenerateHybridIdentity()
	stranger, _ := age.GenerateHybridIdentity()
	dir := t.TempDir()
	plain := filepath.Join(dir, "secret")
	os.WriteFile(plain, []byte("the secret"), 0o600)
	source := filepath.Join(dir, "secret.age")
	if _, err := Seal(Request{Source: plain, Destination: source, Recipients: []Recipient{{PublicKey: classic.Recipient().String()}}}); err != nil {
		t.Fatal(err)
	}
	rec, _ := record.Read(record.PathFor(source))
	rec.Comment, rec.Archive = "why", record.ArchiveTarGz
	if err := record.Replace(record.PathFor(source), rec); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(source)
	beforeRecord, _ := os.ReadFile(record.PathFor(source))

	request := CopyRequest{Root: dir, Source: source, Destination: filepath.Join(dir, "new", "secret.age"),
		Open:       []age.Identity{classic},
		Recipients: []Recipient{{PublicKey: hybrid.Recipient().String(), Host: "laptop"}},
		Verify:     []age.Identity{stranger}}
	checkCopyRestrictions(t, request, classic, hybrid)
	if _, err := Copy(request); err == nil {
		t.Fatal("published without a working check")
	}
	if _, err := os.Lstat(request.Destination); !os.IsNotExist(err) {
		t.Fatalf("unchecked copy exists: %v", err)
	}
	request.Verify = []age.Identity{classic, hybrid}
	if result, err := Copy(request); err != nil || !result.Verified {
		t.Fatalf("%+v %v", result, err)
	}
	plaintext, _, err := decryptFile(request.Destination, DefaultMaxSize, []age.Identity{hybrid})
	if err != nil || string(plaintext) != "the secret" {
		t.Errorf("copy holds %q: %v", plaintext, err)
	}
	report := vault.Inspect(request.Destination, vault.Keyring{})
	if report.Status != vault.NotForThisMachine || len(report.Stanzas) != 1 || report.Stanzas[0].Type != "mlkem768x25519" {
		t.Errorf("report %+v", report)
	}
	copied, err := record.Read(record.PathFor(request.Destination))
	if err != nil || copied.Comment != "why" || copied.Archive != record.ArchiveTarGz || copied.Updated != nil || len(copied.Recipients) != 1 || copied.Recipients[0].Host != "laptop" {
		t.Errorf("record %+v %v", copied, err)
	}

	if _, err := Copy(request); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("existing file: %v", err)
	}
	request.Destination = filepath.Join(dir, "orphan.age")
	os.WriteFile(record.PathFor(request.Destination), []byte("{}"), 0o644)
	if _, err := Copy(request); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("existing record: %v", err)
	}
	after, _ := os.ReadFile(source)
	afterRecord, _ := os.ReadFile(record.PathFor(source))
	if !bytes.Equal(before, after) || !bytes.Equal(beforeRecord, afterRecord) {
		t.Error("the original changed")
	}
}

func checkCopyRestrictions(t *testing.T, request CopyRequest, classic *age.X25519Identity, hybrid *age.HybridIdentity) {
	t.Helper()
	dir := request.Root
	legacy := request
	legacy.Recipients = []Recipient{{PublicKey: classic.Recipient().String(), Host: "host-a", Description: "Old"}}
	legacy.Verify = legacy.Open
	if _, err := Copy(legacy); err == nil || !strings.Contains(err.Error(), "host-a · Old") {
		t.Fatalf("classic-only copy: %v", err)
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	escape := request
	escape.Verify = []age.Identity{hybrid}
	for _, parent := range []string{outside, filepath.Join(dir, "link")} {
		escape.Destination = filepath.Join(parent, "new", "copy.age")
		if _, err := Copy(escape); err == nil {
			t.Fatal("accepted destination outside vault")
		}
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Fatalf("outside vault: %v %v", entries, err)
	}
}
