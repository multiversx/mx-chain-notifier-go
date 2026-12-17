package mocks

import (
	"sync"

	"github.com/streadway/amqp"
)

// RabbitClientMock -
type RabbitClientMock struct {
	mut       sync.RWMutex
	events    map[string]amqp.Publishing
	published map[string][]amqp.Publishing
}

// NewRabbitClientMock -
func NewRabbitClientMock() *RabbitClientMock {
	return &RabbitClientMock{
		events:    make(map[string]amqp.Publishing),
		published: make(map[string][]amqp.Publishing),
	}
}

// Publish -
func (rc *RabbitClientMock) Publish(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
	rc.mut.Lock()
	defer rc.mut.Unlock()

	rc.events[exchange] = msg
	rc.published[exchange] = append(rc.published[exchange], msg)

	return nil
}

// ExchangeDeclare -
func (rc *RabbitClientMock) ExchangeDeclare(name, kind string) error {
	return nil
}

// ConnErrChan -
func (rc *RabbitClientMock) ConnErrChan() chan *amqp.Error {
	return make(chan *amqp.Error)
}

// CloseErrChan -
func (rc *RabbitClientMock) CloseErrChan() chan *amqp.Error {
	return make(chan *amqp.Error)
}

// Reconnect -
func (rc *RabbitClientMock) Reconnect() {
}

// ReopenChannel -
func (rc *RabbitClientMock) ReopenChannel() {
}

// GetEntries -
func (rc *RabbitClientMock) GetEntries() map[string]amqp.Publishing {
	rc.mut.RLock()
	defer rc.mut.RUnlock()

	return rc.events
}

// GetPublished returns every message published to the provided exchange, in order
func (rc *RabbitClientMock) GetPublished(exchange string) []amqp.Publishing {
	rc.mut.RLock()
	defer rc.mut.RUnlock()

	return append([]amqp.Publishing(nil), rc.published[exchange]...)
}

// Close -
func (rc *RabbitClientMock) Close() {
}

// IsInterfaceNil -
func (rc *RabbitClientMock) IsInterfaceNil() bool {
	return rc == nil
}
