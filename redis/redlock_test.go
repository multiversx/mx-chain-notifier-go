package redis_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/multiversx/mx-chain-notifier-go/redis"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createMockRedlockWrapperArgs() redis.ArgsRedlockWrapper {
	return redis.ArgsRedlockWrapper{
		Client:       &mocks.RedisClientMock{},
		TTLInMinutes: 30,
	}
}

func TestNewRedlockWrapper(t *testing.T) {
	t.Parallel()

	t.Run("nil redlock client, should fail", func(t *testing.T) {
		t.Parallel()

		args := createMockRedlockWrapperArgs()
		args.Client = nil

		redlock, err := redis.NewRedlockWrapper(args)
		assert.True(t, check.IfNil(redlock))
		assert.Equal(t, redis.ErrNilRedlockClient, err)
	})

	t.Run("invalid ttl value", func(t *testing.T) {
		t.Parallel()

		args := createMockRedlockWrapperArgs()
		args.TTLInMinutes = 0

		redlock, err := redis.NewRedlockWrapper(args)
		assert.True(t, check.IfNil(redlock))
		assert.True(t, errors.Is(err, redis.ErrZeroValueReceived))
	})

	t.Run("should work", func(t *testing.T) {
		t.Parallel()

		redlock, err := redis.NewRedlockWrapper(createMockRedlockWrapperArgs())
		assert.Nil(t, err)
		assert.False(t, check.IfNil(redlock))
	})
}

func TestRedlockWrapper_ProcessedMarker(t *testing.T) {
	t.Parallel()

	t.Run("marker is checked with HasEntry and set with UpdateEntry", func(t *testing.T) {
		t.Parallel()

		args := createMockRedlockWrapperArgs()
		args.Client = mocks.NewRedisClientMock()

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		processed, err := redlock.WasEventProcessed(context.Background(), "key")
		require.Nil(t, err)
		require.False(t, processed)

		err = redlock.MarkEventProcessed(context.Background(), "key")
		require.Nil(t, err)

		processed, err = redlock.WasEventProcessed(context.Background(), "key")
		require.Nil(t, err)
		require.True(t, processed)
	})

	t.Run("marker is set with the configured ttl", func(t *testing.T) {
		t.Parallel()

		var setTTL time.Duration
		args := createMockRedlockWrapperArgs()
		args.Client = &mocks.RedisClientStub{
			UpdateEntryCalled: func(key string, value bool, ttl time.Duration) error {
				setTTL = ttl
				return nil
			},
		}

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		err = redlock.MarkEventProcessed(context.Background(), "key")
		require.Nil(t, err)
		require.Equal(t, 30*time.Minute, setTTL)
	})

	t.Run("errors are returned", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("expected error")
		args := createMockRedlockWrapperArgs()
		args.Client = &mocks.RedisClientStub{
			HasEntryCalled: func(key string) (bool, error) {
				return false, expectedErr
			},
			UpdateEntryCalled: func(key string, value bool, ttl time.Duration) error {
				return expectedErr
			},
		}

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		_, err = redlock.WasEventProcessed(context.Background(), "key")
		require.Equal(t, expectedErr, err)
		err = redlock.MarkEventProcessed(context.Background(), "key")
		require.Equal(t, expectedErr, err)
	})
}

func TestRedlockWrapper_TryLockAndUnlock(t *testing.T) {
	t.Parallel()

	t.Run("try lock delegates to SetEntry", func(t *testing.T) {
		t.Parallel()

		args := createMockRedlockWrapperArgs()
		args.Client = &mocks.RedisClientStub{
			SetEntryCalled: func(key string, value bool, ttl time.Duration) (bool, error) {
				require.Equal(t, "lockKey", key)
				return true, nil
			},
		}

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		acquired, err := redlock.TryLock(context.Background(), "lockKey")
		require.Nil(t, err)
		require.True(t, acquired)
	})

	t.Run("try lock fails for already-locked key", func(t *testing.T) {
		t.Parallel()

		args := createMockRedlockWrapperArgs()
		args.Client = &mocks.RedisClientStub{
			SetEntryCalled: func(key string, value bool, ttl time.Duration) (bool, error) {
				return false, nil
			},
		}

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		acquired, err := redlock.TryLock(context.Background(), "lockKey")
		require.Nil(t, err)
		require.False(t, acquired)
	})

	t.Run("unlock delegates to DeleteEntry", func(t *testing.T) {
		t.Parallel()

		deleteCalled := false
		args := createMockRedlockWrapperArgs()
		args.Client = &mocks.RedisClientStub{
			DeleteEntryCalled: func(key string) error {
				require.Equal(t, "lockKey", key)
				deleteCalled = true
				return nil
			},
		}

		redlock, err := redis.NewRedlockWrapper(args)
		require.Nil(t, err)

		err = redlock.Unlock(context.Background(), "lockKey")
		require.Nil(t, err)
		require.True(t, deleteCalled)
	})
}

func TestRedlockWrapper_HasConnection(t *testing.T) {
	t.Parallel()

	args := createMockRedlockWrapperArgs()
	args.Client = &mocks.RedisClientStub{
		IsConnectedCalled: func() bool {
			return true
		},
	}

	redlock, err := redis.NewRedlockWrapper(args)
	require.Nil(t, err)

	ok := redlock.HasConnection(context.Background())
	require.True(t, ok)
}
