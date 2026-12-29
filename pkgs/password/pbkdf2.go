package password

import (
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"strings"
)

func (pbkdf2Scheme) prefix() string {
	return "$pbkdf2-sha256$"
}

func (pbkdf2Scheme) defaultCost() Cost {
	return Cost{Passes: defaultIterations}
}

func (pbkdf2Scheme) check(cost Cost) error {
	if cost.Memory != 0 || cost.Threads != 0 || cost.Passes < 1 || cost.Passes > maximumIterations {
		return fmt.Errorf("%w: PBKDF2 takes from 1 to %d iterations in Passes, without Memory or Threads", ErrInvalidSettings, maximumIterations)
	}
	return nil
}

func (pbkdf2Scheme) hash(password string, cost Cost) (string, error) {
	salt := newSalt()
	key, err := pbkdf2.Key(sha256.New, password, salt, int(cost.Passes), keyLength)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$pbkdf2-sha256$i=%d,l=%d$%s$%s", cost.Passes, keyLength, encoding.EncodeToString(salt), encoding.EncodeToString(key)), nil
}

func (scheme pbkdf2Scheme) verify(hash, password string) (bool, error) {
	parsed, err := scheme.parse(hash)
	if err != nil {
		return false, err
	}
	key, err := pbkdf2.Key(sha256.New, password, parsed.salt, int(parsed.cost.Passes), len(parsed.key))
	return err == nil && subtle.ConstantTimeCompare(key, parsed.key) == 1, err
}

func (scheme pbkdf2Scheme) isCurrent(hash string, cost Cost) bool {
	parsed, err := scheme.parse(hash)
	return err == nil && parsed.isCurrent(cost)
}

func (scheme pbkdf2Scheme) parse(hash string) (parsedHash, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 5 {
		return parsedHash{}, ErrInvalidHash
	}
	var cost Cost
	var length int
	if _, err := fmt.Sscanf(parts[2], "i=%d,l=%d", &cost.Passes, &length); err != nil || scheme.check(cost) != nil {
		return parsedHash{}, ErrInvalidHash
	}
	parsed, err := decoded(cost, parts[3], parts[4])
	if err != nil || len(parsed.key) != length {
		return parsedHash{}, ErrInvalidHash
	}
	return parsed, nil
}
