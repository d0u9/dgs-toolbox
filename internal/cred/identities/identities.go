// Package identities finds the private keys on this machine that can decrypt
// age files, derives their public keys, and matches them against the
// recipient folder. Files are recognised by content, never by name.
//
// The rules are in docs/apps/cred/keys.md.
package identities

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/x509"
	"dgs-toolbox/internal/cred/diag"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"

	"dgs-toolbox/internal/cred/recipients"
)

// DefaultMaxSize is the largest file read as a possible identity. Every age
// and SSH private key is far smaller.
const DefaultMaxSize = 128 << 10

// Status says whether an identity can be used.
type Status int

const (
	// Usable identities decrypt as they are.
	Usable Status = iota
	// Protected identities need a passphrase first.
	Protected
	// Unsupported identities are private keys dgs cannot decrypt with.
	Unsupported
	// Invalid identities look like private keys and do not parse.
	Invalid
)

func (s Status) String() string {
	return [...]string{"usable", "protected", "unsupported", "invalid"}[s]
}

// Identity is one private key found on this machine.
type Identity struct {
	// Path is the file, absolute. Line is the line of an age key within its
	// file, since one file holds any number; it is 0 for an SSH key.
	Path string
	Line int
	// Kind names the format: "age", "age post-quantum", "ssh-ed25519", "ssh-rsa", or what an
	// unsupported key is.
	Kind   string
	Status Status
	// Public is the derived public key. It is empty when it cannot be derived:
	// an invalid key, a legacy encrypted PEM key, a plugin identity.
	Public recipients.PublicKey
	// Message explains a status other than Usable.
	Message string
	// Warnings are about the file, such as its permissions.
	Warnings []string
}

// Problem is something wrong with a configured directory or a file in it,
// rather than with an identity.
type Problem = diag.Problem

// Scan is the result of Discover.
type Scan struct {
	Identities []Identity
	Problems   []Problem
}

// Options adjusts Discover.
type Options struct {
	// MaxSize is the largest file read; 0 means DefaultMaxSize.
	MaxSize int64
}

// Discover searches dirs recursively. A missing directory is a problem, not
// an error, so one list can be shared by machines lacking some of them.
// Symbolic links to files are read; links to directories are not followed.
func Discover(dirs []string, options Options) Scan {
	if options.MaxSize <= 0 {
		options.MaxSize = DefaultMaxSize
	}
	var scan Scan
	seen := map[string]bool{}
	for _, dir := range dirs {
		// The configured directory itself may be a link, as ~/.ssh often is.
		root, err := filepath.EvalSymlinks(dir)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				scan.Problems = append(scan.Problems, Problem{Path: dir, Message: "directory does not exist"})
			} else {
				scan.Problems = append(scan.Problems, Problem{Path: dir, Message: err.Error()})
			}
			continue
		}
		walkErr := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				scan.Problems = append(scan.Problems, Problem{Path: path, Message: err.Error()})
				if entry != nil && entry.IsDir() && path != root {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				return nil
			}
			info, err := os.Stat(path)
			if err != nil || info.IsDir() || !info.Mode().IsRegular() || info.Size() > options.MaxSize {
				return nil
			}
			real, err := filepath.EvalSymlinks(path)
			if err != nil || seen[real] {
				return nil
			}
			seen[real] = true
			data, err := os.ReadFile(path)
			if err != nil {
				scan.Problems = append(scan.Problems, Problem{Path: path, Message: err.Error()})
				return nil
			}
			found := Parse(data)
			clear(data)
			if len(found) == 0 {
				return nil
			}
			var warnings []string
			if mode := info.Mode().Perm(); mode&0o077 != 0 {
				warnings = append(warnings, fmt.Sprintf("readable by others (%04o); private keys should be 0600", mode))
			}
			for _, identity := range found {
				identity.Path = path
				identity.Warnings = warnings
				scan.Identities = append(scan.Identities, identity)
			}
			return nil
		})
		if walkErr != nil {
			scan.Problems = append(scan.Problems, Problem{Path: dir, Message: walkErr.Error()})
		}
	}
	sort.SliceStable(scan.Identities, func(i, j int) bool {
		a, b := scan.Identities[i], scan.Identities[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Line < b.Line
	})
	return scan
}

// Parse returns the identities in one file's content, with no Path. Content
// that is not a private key returns none.
func Parse(data []byte) []Identity {
	hasAge, hasPEM := false, false
	for raw := range bytes.Lines(data) {
		line := bytes.TrimSpace(raw)
		// The first PEM block says what the file is: a certificate followed by
		// its private key is not an SSH identity.
		if !hasPEM && bytes.HasPrefix(line, pemStart) {
			if isPrivatePEM(line) {
				return []Identity{parseSSH(bytes.TrimSpace(data))}
			}
			hasPEM = true
		}
		if bytes.HasPrefix(line, []byte(ageAnySecretStart)) || bytes.HasPrefix(line, []byte(agePluginPrefix)) {
			hasAge = true
		}
	}
	if hasAge {
		return parseAge(data)
	}
	return nil
}

var pemStart = []byte("-----BEGIN ")

func isPrivatePEM(line []byte) bool {
	return bytes.HasPrefix(line, pemStart) && bytes.Contains(line, []byte("PRIVATE KEY-----"))
}

// HasPrivateKey reports whether any PEM block in data is a private key, an SSH
// identity or not.
func HasPrivateKey(data []byte) bool {
	for raw := range bytes.Lines(data) {
		if isPrivatePEM(bytes.TrimSpace(raw)) {
			return true
		}
	}
	return false
}

const (
	ageSecretPrefix   = "AGE-SECRET-KEY-1"
	agePQPrefix       = "AGE-SECRET-KEY-PQ-1"
	agePluginPrefix   = "AGE-PLUGIN-"
	ageAnySecretStart = "AGE-SECRET-KEY-"
)

// parseAge reads an age identity file: one key per line, # comments and blank
// lines ignored. Other lines are reported, since age itself refuses the file.
func parseAge(data []byte) []Identity {
	var found []Identity
	number := 0
	for raw := range bytes.Lines(data) {
		number++
		line := string(bytes.TrimSpace(raw))
		identity := Identity{Line: number, Kind: "age"}
		switch {
		case line == "" || strings.HasPrefix(line, "#"):
			continue
		case strings.HasPrefix(line, agePQPrefix):
			identity.Kind = "age post-quantum"
			deriveAge(&identity, line)
		case strings.HasPrefix(line, agePluginPrefix):
			identity.Kind, identity.Status = "age plugin", Unsupported
			identity.Message = "age plugin identities are not supported"
		case strings.HasPrefix(line, ageSecretPrefix):
			deriveAge(&identity, line)
		default:
			identity.Status, identity.Message = Invalid, "line is not an age identity"
		}
		found = append(found, identity)
	}
	return found
}

// parseAgeKey parses a native age private key and returns its public key.
func parseAgeKey(line string) (age.Identity, string, error) {
	if strings.HasPrefix(line, agePQPrefix) {
		key, err := age.ParseHybridIdentity(line)
		if err != nil {
			return nil, "", err
		}
		return key, key.Recipient().String(), nil
	}
	key, err := age.ParseX25519Identity(line)
	if err != nil {
		return nil, "", err
	}
	return key, key.Recipient().String(), nil
}

// deriveAge sets the public key of the age private key on line, or marks the
// identity invalid.
func deriveAge(identity *Identity, line string) {
	_, public, err := parseAgeKey(line)
	if err == nil {
		identity.Public, err = recipients.ParsePublicKey(public)
	}
	if err != nil {
		identity.Status, identity.Message = Invalid, err.Error()
	}
}

func parseSSH(data []byte) Identity {
	identity := Identity{Kind: "ssh"}
	raw, err := ssh.ParseRawPrivateKey(data)
	var missing *ssh.PassphraseMissingError
	switch {
	case errors.As(err, &missing):
		identity.Status, identity.Message = Protected, "protected by a passphrase"
		if missing.PublicKey == nil {
			// Legacy encrypted PEM keeps no public key outside the encryption.
			return identity
		}
		return derived(identity, missing.PublicKey)
	case err != nil:
		identity.Status, identity.Message = Invalid, err.Error()
		return identity
	}
	signer, err := ssh.NewSignerFromKey(raw)
	if err != nil {
		identity.Status, identity.Message = Unsupported, err.Error()
		return identity
	}
	return derived(identity, signer.PublicKey())
}

func derived(identity Identity, key ssh.PublicKey) Identity {
	public, err := recipients.FromSSH(key)
	identity.Kind, identity.Public = string(public.Type), public
	if err != nil {
		identity.Status, identity.Message = Unsupported, err.Error()
	}
	return identity
}

// CanRegister reports whether this identity is an unregistered age recipient.
func (identity Identity) CanRegister(folder recipients.Folder) bool {
	return identity.Public.Recipient() != nil && len(Matches(identity, folder)) == 0
}

// Match is a recipient an identity's public key belongs to.
type Match struct {
	Host string
	Key  recipients.Key
}

// Matches returns every host key equal to the identity's public key. More than
// one is possible when two hosts list the same key, which the folder warns
// about. Unsupported keys never match.
func Matches(identity Identity, folder recipients.Folder) []Match {
	if identity.Public.Recipient() == nil {
		return nil
	}
	var matches []Match
	for _, host := range folder.Hosts {
		for _, key := range host.Keys {
			if key.Key == identity.Public.Key {
				matches = append(matches, Match{Host: host.Name, Key: key})
			}
		}
	}
	return matches
}

// Open reads a usable identity back from its file as an age identity, ready to
// decrypt with. It is read again rather than kept from Discover, so the
// private key is held only while it is being used.
func Open(identity Identity) (age.Identity, error) {
	if identity.Status != Usable {
		return nil, fmt.Errorf("%s identity cannot be opened", identity.Status)
	}
	data, err := os.ReadFile(identity.Path)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	if identity.Line == 0 {
		return agessh.ParseIdentity(data)
	}
	number := 0
	for raw := range bytes.Lines(data) {
		number++
		if number == identity.Line {
			key, _, err := parseAgeKey(string(bytes.TrimSpace(raw)))
			return key, err
		}
	}
	return nil, fmt.Errorf("%s has no line %d", identity.Path, identity.Line)
}

// ErrWrongPassphrase is returned when a passphrase does not unlock a key.
var ErrWrongPassphrase = errors.New("wrong passphrase")

// Unlock opens a passphrase-protected SSH identity with passphrase, for use
// straight away; nothing unlocked is kept here.
func Unlock(identity Identity, passphrase []byte) (age.Identity, error) {
	if identity.Status != Protected || identity.Line != 0 {
		return nil, fmt.Errorf("%s is not a passphrase-protected SSH key", identity.Path)
	}
	data, err := os.ReadFile(identity.Path)
	if err != nil {
		return nil, err
	}
	defer clear(data)
	raw, err := ssh.ParseRawPrivateKeyWithPassphrase(data, passphrase)
	if errors.Is(err, x509.IncorrectPasswordError) {
		return nil, ErrWrongPassphrase
	}
	if err != nil {
		return nil, err
	}
	switch key := raw.(type) {
	case *ed25519.PrivateKey:
		return agessh.NewEd25519Identity(*key)
	case ed25519.PrivateKey:
		return agessh.NewEd25519Identity(key)
	case *rsa.PrivateKey:
		return agessh.NewRSAIdentity(key)
	}
	return nil, fmt.Errorf("age cannot decrypt with %T keys", raw)
}

// PassphraseIdentity is the identity of a file encrypted with age -p.
func PassphraseIdentity(passphrase string) (age.Identity, error) {
	return age.NewScryptIdentity(passphrase)
}

// OpenUsable opens unlocked identities, optionally filtering by public key.
func (s Scan) OpenUsable(accept func(string) bool) ([]age.Identity, error) {
	var ids []age.Identity
	for _, identity := range s.Identities {
		if identity.Status != Usable || (accept != nil && !accept(identity.Public.Key)) {
			continue
		}
		id, err := Open(identity)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
