package password

import (
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

func (bcryptScheme) prefix() string {
	return "$2"
}

func (bcryptScheme) defaultCost() Cost {
	return Cost{Passes: defaultBcryptCost}
}

func (bcryptScheme) check(cost Cost) error {
	if cost.Memory != 0 || cost.Threads != 0 || cost.Passes < uint32(bcrypt.MinCost) || cost.Passes > maximumBcryptCost {
		return fmt.Errorf("%w: bcrypt takes a cost from %d to %d in Passes, without Memory or Threads", ErrInvalidSettings, bcrypt.MinCost, maximumBcryptCost)
	}
	return nil
}

func (bcryptScheme) hash(password string, cost Cost) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), int(cost.Passes))
	return string(hash), err
}

func (scheme bcryptScheme) verify(hash, password string) (bool, error) {
	if _, err := scheme.parse(hash); err != nil {
		return false, err
	}
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		return false, nil
	}
	return err == nil, err
}

func (scheme bcryptScheme) isCurrent(hash string, cost Cost) bool {
	parsed, err := scheme.parse(hash)
	return err == nil && parsed == cost
}

func (scheme bcryptScheme) parse(hash string) (Cost, error) {
	passes, err := bcrypt.Cost([]byte(hash))
	if err != nil || len(hash) != bcryptHashLength || passes > maximumBcryptCost {
		return Cost{}, ErrInvalidHash
	}
	return Cost{Passes: uint32(passes)}, nil
}
