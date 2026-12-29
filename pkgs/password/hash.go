package password

import (
	"context"
	"strings"
)

func (hasher Hasher) Hash(ctx context.Context, password string) (string, error) {
	if err := hasher.wait(ctx); err != nil {
		return "", err
	}
	defer hasher.finish()
	return hasher.scheme.hash(password, hasher.cost)
}

func (hasher Hasher) Verify(ctx context.Context, hash, password string) (bool, error) {
	scheme, err := schemeOf(hash)
	if err != nil {
		return false, err
	}
	if err := hasher.wait(ctx); err != nil {
		return false, err
	}
	defer hasher.finish()
	return scheme.verify(hash, password)
}

func (hasher Hasher) IsOutdated(hash string) bool {
	scheme, err := schemeOf(hash)
	return err != nil || scheme != hasher.scheme || !scheme.isCurrent(hash, hasher.cost)
}

func (hasher Hasher) canImprove(hash, password string) bool {
	current, err := schemeOf(hash)
	return err == nil && hasher.IsOutdated(hash) && readsWhole(current, password) && readsWhole(hasher.scheme, password)
}

func (hasher Hasher) wait(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case hasher.slots <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (hasher Hasher) finish() {
	<-hasher.slots
}

func schemeOf(hash string) (scheme, error) {
	for _, scheme := range schemes {
		if strings.HasPrefix(hash, scheme.prefix()) {
			return scheme, nil
		}
	}
	return nil, ErrInvalidHash
}

func readsWhole(scheme scheme, password string) bool {
	return scheme != schemes[Bcrypt] || len(password) <= maximumBcryptLength
}
