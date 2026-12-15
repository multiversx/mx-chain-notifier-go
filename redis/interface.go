package redis

import (
	"context"
	"time"
)

// LockService defines the behaviour of a lock service component.
// It makes sure that a duplicated entry is not processed multiple times.
type LockService interface {
	WasEventProcessed(ctx context.Context, key string) (bool, error)
	MarkEventProcessed(ctx context.Context, key string) error
	TryLock(ctx context.Context, key string) (bool, error)
	Unlock(ctx context.Context, key string) error
	HasConnection(ctx context.Context) bool
	IsInterfaceNil() bool
}

// RedLockClient defines the behaviour of a cache handler component
type RedLockClient interface {
	SetEntry(ctx context.Context, key string, value bool, ttl time.Duration) (bool, error)
	UpdateEntry(ctx context.Context, key string, value bool, ttl time.Duration) error
	HasEntry(ctx context.Context, key string) (bool, error)
	DeleteEntry(ctx context.Context, key string) error
	Ping(ctx context.Context) (string, error)
	IsConnected(ctx context.Context) bool
	IsInterfaceNil() bool
}
