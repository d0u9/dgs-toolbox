package seal

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"filippo.io/age"

	"dgs-toolbox/internal/atomicfile"
	"dgs-toolbox/internal/cred/publish"
	"dgs-toolbox/internal/cred/record"
)

// CopyRequest encrypts a vault file again as another file.
type CopyRequest struct {
	// Root is the vault containing Destination.
	Root string
	// Source is the age file copied. It and its record are only read.
	Source string
	// Destination is the age file to create. Neither it nor its record may
	// exist; its folder is created when missing.
	Destination string
	// Open are identities that decrypt Source.
	Open       []age.Identity
	Recipients []Recipient
	// Verify are this machine's identities, used to decrypt the new file back.
	// At least one must decrypt it before it is published.
	Verify []age.Identity
	// MaxSize bounds the plaintext; 0 means DefaultMaxSize.
	MaxSize int64
	// Now stamps the record; zero means time.Now.
	Now time.Time
}

// Copy decrypts Source and encrypts it to Recipients as Destination, checked by
// decrypting it back before it gets its name. The format, binary or armored,
// is kept, and the new record carries the comment and archive kind.
func Copy(request CopyRequest) (Result, error) {
	if request.MaxSize <= 0 {
		request.MaxSize = DefaultMaxSize
	}
	if request.Now.IsZero() {
		request.Now = time.Now()
	}
	encryptKeys, err := encryptionKeys(request.Recipients, true)
	if err != nil {
		return Result{}, err
	}
	if len(request.Verify) == 0 {
		return Result{}, errors.New("copying a vault file requires an identity to verify the new ciphertext")
	}
	result := Result{Path: request.Destination, RecordPath: record.PathFor(request.Destination)}
	rec, err := record.Read(record.PathFor(request.Source))
	missing := errors.Is(err, fs.ErrNotExist)
	if err != nil && !missing {
		return Result{}, err
	}
	plaintext, armored, err := decryptFile(request.Source, request.MaxSize, request.Open)
	if err != nil {
		return Result{}, err
	}
	defer clear(plaintext)
	if missing {
		rec.Archive = archiveOf(plaintext)
	}
	result.Archived = rec.Archive != ""
	result.PlaintextSize, result.SHA256 = int64(len(plaintext)), sha256.Sum256(plaintext)

	dir, err := copyDirectory(request.Root, result.Path)
	if err != nil {
		return Result{}, err
	}
	defer dir.Close()
	name := filepath.Base(result.Path)
	err = publish.InDirectory(dir, name, atomicfile.ModeOf(request.Source, 0o644), func(dst io.Writer) error {
		return encryptFormat(dst, plaintext, encryptKeys, armored)
	}, func(part io.Reader) error {
		return verifyReader(context.Background(), part, result.SHA256, request.Verify)
	})
	if err != nil {
		return Result{}, err
	}
	result.Verified = true
	rec.Created, rec.Updated = request.Now, nil
	setEncryption(&rec, request.Recipients, "")
	if err := record.CreateIn(dir, record.PathFor(name), rec); err != nil {
		return result, fmt.Errorf("%s was published, but its record was not written: %w", request.Destination, err)
	}
	return result, nil
}

// Pin the parent for both publications. No operation reopens it by path.
func copyDirectory(root, destination string) (*os.Root, error) {
	rel, err := filepath.Rel(root, destination)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return nil, errors.New("destination must be inside the vault")
	}
	vault, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer vault.Close()
	parent := filepath.Dir(rel)
	if err := vault.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	dir, err := vault.OpenRoot(parent)
	if err != nil {
		return nil, err
	}
	name := filepath.Base(rel)
	for _, path := range []string{name, record.PathFor(name)} {
		if _, err := dir.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			dir.Close()
			if err == nil {
				return nil, fmt.Errorf("%s already exists", path)
			}
			return nil, err
		}
	}
	return dir, nil
}
