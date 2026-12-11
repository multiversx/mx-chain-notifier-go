package mocks

import (
	"context"
	"errors"
	"sync"
)

// ErrLockerMockUnlockFailed is returned by LockerMock when an unlock is set to fail
var ErrLockerMockUnlockFailed = errors.New("locker mock: unlock failed")

// LockerMock is a LockService that keeps its keys in memory, so that a key set by
// MarkEventProcessed or TryLock really exists until Unlock removes it. Unlock can be set to fail.
type LockerMock struct {
	mut              sync.Mutex
	keys             map[string]struct{}
	unlockFailures   map[string]int
	unlockCallsByKey map[string]int
}

// NewLockerMock -
func NewLockerMock() *LockerMock {
	return &LockerMock{
		keys:             make(map[string]struct{}),
		unlockFailures:   make(map[string]int),
		unlockCallsByKey: make(map[string]int),
	}
}

// FailNextUnlocks makes the next numFailures unlocks of the provided key fail
func (lm *LockerMock) FailNextUnlocks(key string, numFailures int) {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	lm.unlockFailures[key] = numFailures
}

// HasKey returns true if the provided key is set
func (lm *LockerMock) HasKey(key string) bool {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	_, ok := lm.keys[key]
	return ok
}

// NumUnlockCalls returns how many times Unlock was called for the provided key
func (lm *LockerMock) NumUnlockCalls(key string) int {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	return lm.unlockCallsByKey[key]
}

// WasEventProcessed returns true if the key is set
func (lm *LockerMock) WasEventProcessed(_ context.Context, key string) (bool, error) {
	return lm.HasKey(key), nil
}

// MarkEventProcessed sets the key
func (lm *LockerMock) MarkEventProcessed(_ context.Context, key string) error {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	lm.keys[key] = struct{}{}
	return nil
}

// TryLock sets the key and returns true if it was not already set
func (lm *LockerMock) TryLock(_ context.Context, key string) (bool, error) {
	return lm.setIfAbsent(key), nil
}

// Unlock removes the key, unless it is set to fail
func (lm *LockerMock) Unlock(_ context.Context, key string) error {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	lm.unlockCallsByKey[key]++
	if lm.unlockFailures[key] > 0 {
		lm.unlockFailures[key]--
		return ErrLockerMockUnlockFailed
	}

	delete(lm.keys, key)
	return nil
}

// HasConnection -
func (lm *LockerMock) HasConnection(_ context.Context) bool {
	return true
}

// IsInterfaceNil -
func (lm *LockerMock) IsInterfaceNil() bool {
	return lm == nil
}

func (lm *LockerMock) setIfAbsent(key string) bool {
	lm.mut.Lock()
	defer lm.mut.Unlock()

	_, ok := lm.keys[key]
	if ok {
		return false
	}

	lm.keys[key] = struct{}{}
	return true
}
