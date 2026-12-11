package disabled

import "context"

type disabledRedlockWrapper struct {
}

// NewDisabledRedlockWrapper creates a new disabled Redlock wrapper
func NewDisabledRedlockWrapper() *disabledRedlockWrapper {
	return &disabledRedlockWrapper{}
}

// WasEventProcessed returns false and nil
func (drw *disabledRedlockWrapper) WasEventProcessed(_ context.Context, _ string) (bool, error) {
	return false, nil
}

// MarkEventProcessed returns nil
func (drw *disabledRedlockWrapper) MarkEventProcessed(_ context.Context, _ string) error {
	return nil
}

// TryLock returns true and nil
func (drw *disabledRedlockWrapper) TryLock(_ context.Context, _ string) (bool, error) {
	return true, nil
}

// Unlock returns nil
func (drw *disabledRedlockWrapper) Unlock(_ context.Context, _ string) error {
	return nil
}

// HasConnection returns true
func (drw *disabledRedlockWrapper) HasConnection(_ context.Context) bool {
	return true
}

// IsInterfaceNil returns true if there is no value under the interface
func (drw *disabledRedlockWrapper) IsInterfaceNil() bool {
	return drw == nil
}
