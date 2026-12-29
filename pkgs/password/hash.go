package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

func (hasher Hasher) Hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, saltLength)
	_, _ = rand.Read(salt)
	key, err := hasher.derive(ctx, password, salt, hasher.cost, keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version,
		hasher.cost.Memory, hasher.cost.Passes, hasher.cost.Threads, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

func (hasher Hasher) Verify(ctx context.Context, hash, password string) (bool, error) {
	parsed, err := parse(hash)
	if err != nil {
		return false, err
	}
	key, err := hasher.derive(ctx, password, parsed.salt, parsed.cost, uint32(len(parsed.key)))
	return err == nil && subtle.ConstantTimeCompare(key, parsed.key) == 1, err
}

func (hasher Hasher) IsOutdated(hash string) bool {
	parsed, err := parse(hash)
	return err != nil || parsed.cost != hasher.cost || len(parsed.key) != keyLength || len(parsed.salt) != saltLength
}

func (hasher Hasher) derive(ctx context.Context, password string, salt []byte, cost Cost, length uint32) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	select {
	case hasher.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-hasher.slots }()
	return argon2.IDKey([]byte(password), salt, cost.Passes, cost.Memory, cost.Threads, length), nil
}

func (cost Cost) check() error {
	if cost.Passes < 1 || cost.Passes > maximumPasses || cost.Threads < 1 || cost.Memory < 8*uint32(cost.Threads) || cost.Memory > maximumMemory {
		return fmt.Errorf("%w: a hash can't use %d KiB, %d passes and %d threads", ErrInvalidSettings, cost.Memory, cost.Passes, cost.Threads)
	}
	return nil
}

func parse(hash string) (parsedHash, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return parsedHash{}, ErrInvalidHash
	}
	var parsed parsedHash
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &parsed.cost.Memory, &parsed.cost.Passes, &parsed.cost.Threads); err != nil || parsed.cost.check() != nil {
		return parsedHash{}, ErrInvalidHash
	}
	var saltErr, keyErr error
	parsed.salt, saltErr = encoding.DecodeString(parts[4])
	parsed.key, keyErr = encoding.DecodeString(parts[5])
	if saltErr != nil || keyErr != nil || len(parsed.salt) == 0 || len(parsed.key) < saltLength {
		return parsedHash{}, ErrInvalidHash
	}
	return parsed, nil
}
