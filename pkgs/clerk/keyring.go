package clerk

import (
	"context"
	"fmt"
	"time"

	sdk "github.com/clerk/clerk-sdk-go/v2"
)

func (keys *keyring) find(ctx context.Context, id string) (*sdk.JSONWebKey, error) {
	keys.mutex.Lock()
	if key, isKnown := keys.known[id]; isKnown {
		keys.mutex.Unlock()
		return key, nil
	}
	if keys.running == nil {
		if keys.isFresh() {
			defer keys.mutex.Unlock()
			return nil, keys.missing()
		}
		keys.running = make(chan struct{})
		go keys.refresh(context.WithoutCancel(ctx), keys.running)
	}
	running := keys.running
	keys.mutex.Unlock()
	select {
	case <-running:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	if key, isKnown := keys.known[id]; isKnown {
		return key, nil
	}
	return nil, keys.missing()
}

func (keys *keyring) isFresh() bool {
	if keys.failure != nil {
		return time.Since(keys.fetchedAt) < retryInterval
	}
	return time.Since(keys.fetchedAt) < refreshInterval
}

func (keys *keyring) missing() error {
	if keys.failure != nil {
		return fmt.Errorf("fetch Clerk's keys: %w", keys.failure)
	}
	return errUnknownKey
}

func (keys *keyring) refresh(ctx context.Context, done chan struct{}) {
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	set, err := keys.fetch(ctx)
	keys.mutex.Lock()
	defer keys.mutex.Unlock()
	keys.failure, keys.fetchedAt, keys.running = err, time.Now(), nil
	if err == nil {
		keys.known = map[string]*sdk.JSONWebKey{}
		for _, key := range set.Keys {
			if key != nil && key.KeyID != "" {
				keys.known[key.KeyID] = key
			}
		}
	}
	close(done)
}
