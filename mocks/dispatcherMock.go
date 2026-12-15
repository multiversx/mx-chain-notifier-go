package mocks

import (
	"encoding/json"

	"github.com/google/uuid"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
)

// DispatcherMock -
type DispatcherMock struct {
	id       uuid.UUID
	consumer *ConsumerMock
	hub      dispatcher.Hub
}

// NewDispatcherMock -
func NewDispatcherMock(consumer *ConsumerMock, hub dispatcher.Hub) *DispatcherMock {
	return &DispatcherMock{
		id:       uuid.New(),
		consumer: consumer,
		hub:      hub,
	}
}

// GetID -
func (d *DispatcherMock) GetID() uuid.UUID {
	return d.id
}

// PreparePushEvents -
func (d *DispatcherMock) PreparePushEvents(events []data.Event) ([]byte, error) {
	return json.Marshal(events)
}

// SendPushEvents -
func (d *DispatcherMock) SendPushEvents(message []byte) {
	var events []data.Event
	_ = json.Unmarshal(message, &events)
	d.consumer.Receive(events)
}

// BlockEvents -
func (d *DispatcherMock) BlockEvents(event data.BlockEventsWithOrder) {
}

// RevertEvent -
func (d *DispatcherMock) RevertEvent(event data.RevertBlock) {
}

// FinalizedEvent -
func (d *DispatcherMock) FinalizedEvent(event data.FinalizedBlock) {
}

// TxsEvent -
func (d *DispatcherMock) TxsEvent(event data.BlockTxs) {
}

// ScrsEvent -
func (d *DispatcherMock) ScrsEvent(event data.BlockScrs) {
}

// StateAccessesEvent -
func (d *DispatcherMock) StateAccessesEvent(event data.BlockStateAccesses) {
}

// Subscribe -
func (d *DispatcherMock) Subscribe(event data.SubscribeEvent) error {
	return d.hub.Subscribe(event)
}

// Register -
func (d *DispatcherMock) Register() {
	d.hub.RegisterEvent(d)
}

// Unregister -
func (d *DispatcherMock) Unregister() {
	d.hub.UnregisterEvent(d)
}
