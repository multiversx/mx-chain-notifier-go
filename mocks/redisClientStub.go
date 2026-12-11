package mocks

import (
	"context"
	"time"
)

// RedisClientStub -
type RedisClientStub struct {
	SetEntryCalled    func(key string, value bool, ttl time.Duration) (bool, error)
	UpdateEntryCalled func(key string, value bool, ttl time.Duration) error
	HasEntryCalled    func(key string) (bool, error)
	DeleteEntryCalled func(key string) error
	PingCalled        func() (string, error)
	IsConnectedCalled func() bool
}

// SetEntry -
func (rc *RedisClientStub) SetEntry(_ context.Context, key string, value bool, ttl time.Duration) (bool, error) {
	if rc.SetEntryCalled != nil {
		return rc.SetEntryCalled(key, value, ttl)
	}

	return false, nil
}

// UpdateEntry -
func (rc *RedisClientStub) UpdateEntry(_ context.Context, key string, value bool, ttl time.Duration) error {
	if rc.UpdateEntryCalled != nil {
		return rc.UpdateEntryCalled(key, value, ttl)
	}

	return nil
}

// HasEntry -
func (rc *RedisClientStub) HasEntry(_ context.Context, key string) (bool, error) {
	if rc.HasEntryCalled != nil {
		return rc.HasEntryCalled(key)
	}

	return false, nil
}

// DeleteEntry -
func (rc *RedisClientStub) DeleteEntry(_ context.Context, key string) error {
	if rc.DeleteEntryCalled != nil {
		return rc.DeleteEntryCalled(key)
	}

	return nil
}

// Ping -
func (rc *RedisClientStub) Ping(_ context.Context) (string, error) {
	if rc.PingCalled != nil {
		return rc.PingCalled()
	}

	return "", nil
}

// IsConnected -
func (rc *RedisClientStub) IsConnected(_ context.Context) bool {
	if rc.IsConnectedCalled != nil {
		return rc.IsConnectedCalled()
	}

	return false
}

// IsInterfaceNil -
func (rc *RedisClientStub) IsInterfaceNil() bool {
	return false
}
