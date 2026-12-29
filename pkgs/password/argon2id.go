package password

import (
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

func (argon2idScheme) prefix() string {
	return "$argon2id$"
}

func (argon2idScheme) defaultCost() Cost {
	return DefaultCost
}

func (argon2idScheme) check(cost Cost) error {
	if cost.Passes < 1 || cost.Passes > maximumPasses || cost.Threads < 1 || cost.Memory < 8*uint32(cost.Threads) || cost.Memory > maximumMemory {
		return fmt.Errorf("%w: a hash can't use %d KiB, %d passes and %d threads", ErrInvalidSettings, cost.Memory, cost.Passes, cost.Threads)
	}
	return nil
}

func (argon2idScheme) hash(password string, cost Cost) (string, error) {
	salt := newSalt()
	key := argon2.IDKey([]byte(password), salt, cost.Passes, cost.Memory, cost.Threads, keyLength)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		cost.Memory, cost.Passes, cost.Threads, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

func (scheme argon2idScheme) verify(hash, password string) (bool, error) {
	parsed, err := scheme.parse(hash)
	if err != nil {
		return false, err
	}
	key := argon2.IDKey([]byte(password), parsed.salt, parsed.cost.Passes, parsed.cost.Memory, parsed.cost.Threads, uint32(len(parsed.key)))
	return subtle.ConstantTimeCompare(key, parsed.key) == 1, nil
}

func (scheme argon2idScheme) isCurrent(hash string, cost Cost) bool {
	parsed, err := scheme.parse(hash)
	return err == nil && parsed.isCurrent(cost)
}

func (scheme argon2idScheme) parse(hash string) (parsedHash, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return parsedHash{}, ErrInvalidHash
	}
	var cost Cost
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &cost.Memory, &cost.Passes, &cost.Threads); err != nil || scheme.check(cost) != nil {
		return parsedHash{}, ErrInvalidHash
	}
	return decoded(cost, parts[4], parts[5])
}

func newSalt() []byte {
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt)
	return salt
}

func decoded(cost Cost, salt, key string) (parsedHash, error) {
	parsed := parsedHash{cost: cost}
	var saltErr, keyErr error
	parsed.salt, saltErr = encoding.DecodeString(salt)
	parsed.key, keyErr = encoding.DecodeString(key)
	if saltErr != nil || keyErr != nil || len(parsed.salt) == 0 || len(parsed.key) < saltLength {
		return parsedHash{}, ErrInvalidHash
	}
	return parsed, nil
}

func (parsed parsedHash) isCurrent(cost Cost) bool {
	return parsed.cost == cost && len(parsed.key) == keyLength && len(parsed.salt) == saltLength
}
