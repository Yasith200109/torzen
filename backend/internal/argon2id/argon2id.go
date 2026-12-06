// Package argon2id hashes passwords with Argon2id (RFC 9106) in PHC string format.
package argon2id

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Hasher uses OWASP's minimum-recommended parameters: 19 MiB, 2 passes, 1 lane.
// A semaphore bounds concurrent hashing so a login flood cannot exhaust memory.
type Hasher struct {
	Memory, Time uint32
	Threads      uint8
	slots        chan struct{}
}

// New returns a Hasher allowing at most maxConcurrent simultaneous operations.
func New(maxConcurrent int) *Hasher {
	return &Hasher{Memory: 19 * 1024, Time: 2, Threads: 1, slots: make(chan struct{}, maxConcurrent)}
}

const keyLen, saltLen = 32, 16

var b64 = base64.RawStdEncoding

func (h *Hasher) Hash(password string) (string, error) {
	h.slots <- struct{}{}
	defer func() { <-h.slots }()
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, h.Time, h.Memory, h.Threads, keyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, h.Memory, h.Time, h.Threads, b64.EncodeToString(salt), b64.EncodeToString(key)), nil
}

// Verify returns (false, nil) for a wrong password and an error for a malformed hash.
func (h *Hasher) Verify(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("unsupported hash format")
	}
	var version int
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, errors.New("bad argon2 parameters")
	}
	// Refuse stored parameters that would let a corrupted row exhaust memory.
	if m < 8 || m > 256*1024 || t < 1 || t > 10 || p < 1 || p > 8 {
		return false, errors.New("argon2 parameters out of range")
	}
	salt, err1 := b64.DecodeString(parts[4])
	want, err2 := b64.DecodeString(parts[5])
	if err1 != nil || err2 != nil || len(want) < 16 || len(want) > 64 || len(salt) < 8 {
		return false, errors.New("bad argon2 encoding")
	}
	h.slots <- struct{}{}
	defer func() { <-h.slots }()
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
