package redis

import (
	"context"
	"fmt"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/check"
)

type ArgsRedlockWrapper struct {
	Client       RedLockClient
	TTLInMinutes uint32
}

type redlockWrapper struct {
	client RedLockClient
	ttl    time.Duration
}

// NewRedlockWrapper create a new redLock based on a cache instance
func NewRedlockWrapper(args ArgsRedlockWrapper) (*redlockWrapper, error) {
	if check.IfNil(args.Client) {
		return nil, ErrNilRedlockClient
	}
	if args.TTLInMinutes == 0 {
		return nil, fmt.Errorf("%w for TTL in minutes", ErrZeroValueReceived)
	}

	ttl := time.Minute * time.Duration(args.TTLInMinutes)

	return &redlockWrapper{
		client: args.Client,
		ttl:    ttl,
	}, nil
}

// WasEventProcessed returns true if the event has a processed marker
func (r *redlockWrapper) WasEventProcessed(ctx context.Context, key string) (bool, error) {
	return r.client.HasEntry(ctx, key)
}

// MarkEventProcessed sets the processed marker of the event. It is meant to be set once the event
// has been published, and it is not removed: it only expires.
func (r *redlockWrapper) MarkEventProcessed(ctx context.Context, key string) error {
	return r.client.UpdateEntry(ctx, key, true, r.ttl)
}

// TryLock attempts to acquire a mutual-exclusion lock for the given key,
// returning true if it was acquired. Unlike the processed marker, a lock
// acquired here is meant to be released with Unlock once the caller is done;
// the TTL only bounds how long the lock can be held if the caller crashes
// before releasing it.
func (r *redlockWrapper) TryLock(ctx context.Context, key string) (bool, error) {
	return r.client.SetEntry(ctx, key, true, r.ttl)
}

// Unlock releases a lock previously acquired with TryLock.
func (r *redlockWrapper) Unlock(ctx context.Context, key string) error {
	return r.client.DeleteEntry(ctx, key)
}

// HasConnection returns true if the redis client is connected
func (r *redlockWrapper) HasConnection(ctx context.Context) bool {
	return r.client.IsConnected(ctx)
}

// IsInterfaceNil returns true if there is no value under the interface
func (r *redlockWrapper) IsInterfaceNil() bool {
	return r == nil
}
