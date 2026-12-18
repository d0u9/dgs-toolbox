package recipients

import (
	"crypto/rsa"
	"errors"
	"fmt"
	"strings"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
)

// KeyType is the kind of public key a recipient is.
type KeyType string

const (
	// TypeHybrid is age's post-quantum ML-KEM-768 + X25519 key.
	TypeHybrid  KeyType = "age-mlkem768x25519"
	TypeX25519  KeyType = "age-x25519"
	TypeED25519 KeyType = "ssh-ed25519"
	TypeRSA     KeyType = "ssh-rsa"
)

// MinRSABits is the shortest RSA key accepted as a recipient.
const MinRSABits = 2048

// PublicKey holds public metadata and an optional age recipient.
type PublicKey struct {
	Type KeyType
	// Key is the canonical form: the age1… string, or an SSH key's type and
	// base64 body without its comment. Two spellings of one key have the same
	// Key, so it is what keys are compared by.
	Key string
	// Fingerprint is the SHA256 fingerprint ssh-keygen -l shows, for SSH keys.
	// An age key has none.
	Fingerprint string
	recipient   age.Recipient
}

// PostQuantum reports whether a file encrypted to the key resists a quantum
// computer. Such a key is never combined with one that does not.
func (k PublicKey) PostQuantum() bool { return k.Type == TypeHybrid }

// Recipient returns nil when age cannot encrypt to this public key.
func (k PublicKey) Recipient() age.Recipient { return k.recipient }

// ParsePublicKey parses one recipient as written in a host file: an age
// recipient, or an ssh-ed25519 or ssh-rsa public key with an optional trailing
// comment. Anything age cannot encrypt to is refused with the reason.
func ParsePublicKey(text string) (PublicKey, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return PublicKey{}, errors.New("public key is empty")
	}
	if strings.HasPrefix(text, "age1") {
		return parseAge(text)
	}
	return parseSSH(text)
}

func parseAge(text string) (PublicKey, error) {
	// Bech32's human-readable part runs to the last "1": "age" for an X25519
	// key, "age1pq" for a post-quantum one, "age1<name>" for a plugin's.
	var parsed PublicKey
	var err error
	switch hrp := text[:strings.LastIndex(text, "1")]; hrp {
	case "age":
		parsed.Type = TypeX25519
		parsed.recipient, err = age.ParseX25519Recipient(text)
	case "age1pq":
		parsed.Type = TypeHybrid
		parsed.recipient, err = age.ParseHybridRecipient(text)
	default:
		return PublicKey{}, fmt.Errorf("age plugin recipients (%s1…) are not supported", hrp)
	}
	if err != nil {
		return PublicKey{}, err
	}
	// age accepts one spelling of a recipient, so the text is canonical.
	parsed.Key = text
	return parsed, nil
}

func parseSSH(text string) (PublicKey, error) {
	key, _, options, rest, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil {
		return PublicKey{}, fmt.Errorf("not an age or SSH public key: %w", err)
	}
	if len(options) > 0 {
		return PublicKey{}, errors.New("SSH public key has authorized_keys options; write the key alone")
	}
	if len(strings.TrimSpace(string(rest))) > 0 {
		return PublicKey{}, errors.New("more than one SSH public key")
	}
	parsed, err := FromSSH(key)
	if err != nil {
		return PublicKey{}, err
	}
	return parsed, nil
}

// FromSSH always returns the SSH public key and fingerprint. The error
// describes why the key cannot also be used as an age recipient.
func FromSSH(key ssh.PublicKey) (PublicKey, error) {
	parsed := PublicKey{
		Type:        KeyType(key.Type()),
		Key:         strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))),
		Fingerprint: ssh.FingerprintSHA256(key),
	}
	recipient, err := sshRecipient(key)
	if err == nil {
		parsed.recipient = recipient
	}
	return parsed, err
}

func sshRecipient(key ssh.PublicKey) (age.Recipient, error) {
	switch key.Type() {
	case ssh.KeyAlgoED25519:
		return agessh.NewEd25519Recipient(key)
	case ssh.KeyAlgoRSA:
		crypto, ok := key.(ssh.CryptoPublicKey)
		if !ok {
			return nil, errors.New("unreadable RSA key")
		}
		rsaKey, ok := crypto.CryptoPublicKey().(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("unreadable RSA key")
		}
		if bits := rsaKey.N.BitLen(); bits < MinRSABits {
			return nil, fmt.Errorf("RSA key is %d bits, shorter than %d", bits, MinRSABits)
		}
		return agessh.NewRSARecipient(key)
	default:
		return nil, fmt.Errorf("age cannot encrypt to %s keys; use ssh-ed25519, ssh-rsa or an age key", key.Type())
	}
}
