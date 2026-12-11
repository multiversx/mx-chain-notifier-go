package redis

import (
	"context"
	"time"

	"github.com/go-redis/redis/v8"
)

const (
	pongValue = "PONG"
)

type redisClientWrapper struct {
	redis *redis.Client
}

// NewRedisClientWrapper creates a wrapper over redis client instance. This is an abstraction
// over different redis connections: single instance, sentinel, cluster.
func NewRedisClientWrapper(redis *redis.Client) *redisClientWrapper {
	return &redisClientWrapper{
		redis: redis,
	}
}

// SetEntry will try to update a key value entry in redis database
func (rc *redisClientWrapper) SetEntry(ctx context.Context, key string, value bool, ttl time.Duration) (bool, error) {
	return rc.redis.SetNX(ctx, key, value, ttl).Result()
}

// UpdateEntry will set a key value entry in redis database, overwriting the existing value
func (rc *redisClientWrapper) UpdateEntry(ctx context.Context, key string, value bool, ttl time.Duration) error {
	return rc.redis.Set(ctx, key, value, ttl).Err()
}

// HasEntry will check if a key entry exists in redis database
func (rc *redisClientWrapper) HasEntry(ctx context.Context, key string) (bool, error) {
	numKeys, err := rc.redis.Exists(ctx, key).Result()
	if err != nil {
		return false, err
	}

	return numKeys > 0, nil
}

// DeleteEntry will delete a key entry from redis database
func (rc *redisClientWrapper) DeleteEntry(ctx context.Context, key string) error {
	return rc.redis.Del(ctx, key).Err()
}

// Ping will check if Redis instance is reponding
func (rc *redisClientWrapper) Ping(ctx context.Context) (string, error) {
	return rc.redis.Ping(ctx).Result()
}

// IsConnected will check if Redis is connected
func (rc *redisClientWrapper) IsConnected(ctx context.Context) bool {
	pong, err := rc.Ping(context.Background())
	return err == nil && pong == pongValue
}

// IsInterfaceNil returns true if there is no value under the interface
func (rc *redisClientWrapper) IsInterfaceNil() bool {
	return rc == nil
}
