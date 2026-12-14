package ws_test

import (
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/mock"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher/ws"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testWriter implements io.WriteCloser
type testWriter struct{}

// Write implements io.Writer interface for testing
func (tw *testWriter) Write(p []byte) (n int, err error) {
	return 0, nil
}

// Close implements io.Closer interface for testing
func (tw *testWriter) Close() error {
	return nil
}

func createMockWSDispatcherArgs() ws.ArgsWSDispatcher {
	args := ws.ArgsWSDispatcher{}

	args.Dispatcher = &mocks.HubStub{}
	args.Conn = &mocks.WSConnStub{}
	args.Marshaller = &mock.MarshalizerMock{}
	return args
}

func TestNewWebSocketDispatcher(t *testing.T) {
	t.Parallel()

	t.Run("nil hub handler", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.Dispatcher = nil

		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, wd)
		assert.Equal(t, ws.ErrNilDispatcher, err)
	})

	t.Run("nil ws conn", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.Conn = nil

		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, wd)
		assert.Equal(t, ws.ErrNilWSConn, err)
	})

	t.Run("nil marshaller", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.Marshaller = nil

		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, wd)
		assert.Equal(t, common.ErrNilMarshaller, err)
	})

	t.Run("should work", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, err)
		require.NotNil(t, wd)
	})
}

func TestWritePump(t *testing.T) {
	t.Parallel()

	args := createMockWSDispatcherArgs()

	numCalls := uint32(0)

	wasCalled := false
	args.Conn = &mocks.WSConnStub{
		NextWriterCalled: func(message int) (io.WriteCloser, error) {
			wasCalled = true

			if numCalls > 0 {
				return nil, errors.New("new error")
			}

			numCalls++
			return &testWriter{}, nil
		},
	}

	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	events := []data.Event{
		{
			Address: "addr1",
		},
	}

	wd.PushEvents(events)
	wd.PushEvents(events)

	wd.WritePump()

	assert.True(t, wasCalled)
}

func TestReadPump(t *testing.T) {
	t.Parallel()

	args := createMockWSDispatcherArgs()

	numCalls := uint32(0)

	wasCalled := false
	args.Conn = &mocks.WSConnStub{
		ReadMessageCalled: func() (messageType int, p []byte, err error) {
			wasCalled = true

			if numCalls > 0 {
				return 0, nil, errors.New("new error")
			}

			numCalls++
			return 0, nil, nil
		},
	}

	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	wd.ReadPump()

	assert.True(t, wasCalled)
}

func TestReadPump_RejectedSubscribeEventIsReportedToClient(t *testing.T) {
	t.Parallel()

	readMessages := func(messages ...string) func() (int, []byte, error) {
		idx := 0
		return func() (int, []byte, error) {
			if idx >= len(messages) {
				return 0, nil, errors.New("connection closed")
			}
			idx++
			return 0, []byte(messages[idx-1]), nil
		}
	}

	t.Run("rejected subscribe event sends a subscription error", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		subscribeErr := errors.New("too many subscriptions")
		args.Dispatcher = &mocks.HubStub{
			SubscribeCalled: func(event data.SubscribeEvent) error {
				return subscribeErr
			},
		}
		args.Conn = &mocks.WSConnStub{ReadMessageCalled: readMessages(`{"subscriptionEntries":[]}`)}

		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, err)

		wd.ReadPump()

		errorBytes, _ := json.Marshal(&data.SubscriptionError{Error: subscribeErr.Error()})
		expected, _ := json.Marshal(&data.WebSocketEvent{
			Type: common.SubscriptionError,
			Data: errorBytes,
		})
		require.Equal(t, expected, wd.ReadSendChannel())
		require.Contains(t, string(expected), `"type":"subscription_error"`)
	})

	t.Run("accepted subscribe event sends nothing", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.Conn = &mocks.WSConnStub{ReadMessageCalled: readMessages(`{"subscriptionEntries":[]}`)}

		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, err)

		wd.ReadPump()

		// the send channel is closed by ReadPump and holds nothing
		require.Nil(t, wd.ReadSendChannel())
	})
}

func TestPushEvents(t *testing.T) {
	t.Parallel()

	args := createMockWSDispatcherArgs()
	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	events := []data.Event{
		{
			Address:    "addr1",
			Identifier: "id1",
		},
	}
	eventBytes, _ := json.Marshal(events)

	wd.PushEvents(events)

	wsEvent := &data.WebSocketEvent{
		Type: common.PushLogsAndEvents,
		Data: eventBytes,
	}
	expectedEventBytes, _ := json.Marshal(wsEvent)

	eventsData := wd.ReadSendChannel()

	require.Equal(t, expectedEventBytes, eventsData)
}

func TestPushEvents_FullSendBufferDoesNotBlock(t *testing.T) {
	t.Parallel()

	var closeCalls int32
	args := createMockWSDispatcherArgs()
	args.Conn = &mocks.WSConnStub{
		CloseCalled: func() error {
			atomic.AddInt32(&closeCalls, 1)
			return nil
		},
	}

	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	events := []data.Event{
		{
			Address: "addr1",
		},
	}

	// fill the send channel's buffer without anything draining it,
	// simulating a subscriber that stopped reading
	for i := 0; i < ws.SendChanCap; i++ {
		wd.PushEvents(events)
	}
	require.Equal(t, int32(0), atomic.LoadInt32(&closeCalls))

	// this call must not block now that the buffer is full
	done := make(chan struct{})
	go func() {
		wd.PushEvents(events)
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("PushEvents blocked on a full send buffer instead of dropping the subscriber")
	}

	require.Equal(t, int32(1), atomic.LoadInt32(&closeCalls))
}

func TestPushEvents_ConcurrentWithReadPumpClose_NoPanic(t *testing.T) {
	t.Parallel()

	args := createMockWSDispatcherArgs()
	args.Conn = &mocks.WSConnStub{
		ReadMessageCalled: func() (messageType int, p []byte, err error) {
			return 0, nil, errors.New("connection closed")
		},
	}

	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	events := []data.Event{
		{
			Address: "addr1",
		},
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go func() {
		defer wg.Done()
		for i := 0; i < 1000; i++ {
			wd.PushEvents(events)
		}
	}()

	go func() {
		defer wg.Done()
		// readPump exits immediately (ReadMessage errors) and closes the send channel
		wd.ReadPump()
	}()

	wg.Wait()
}

func TestBlockEventsWithOrder(t *testing.T) {
	t.Parallel()

	args := createMockWSDispatcherArgs()
	wd, err := ws.NewTestWSDispatcher(args)
	require.Nil(t, err)

	txs := map[string]*outport.TxInfo{
		"txHash1": {
			Transaction: &transaction.Transaction{
				Nonce: 1,
			},
			ExecutionOrder: 1,
		},
	}
	blockData := data.BlockEventsWithOrder{
		Hash:      "hash1",
		ShardID:   1,
		TimeStamp: 1234,
		Txs:       txs,
	}
	blockDataBytes, err := json.Marshal(blockData)
	require.Nil(t, err)

	wd.BlockEvents(blockData)

	wsEvent := &data.WebSocketEvent{
		Type: common.BlockEvents,
		Data: blockDataBytes,
	}
	expectedEventBytes, _ := json.Marshal(wsEvent)

	eventsData := wd.ReadSendChannel()

	require.Equal(t, expectedEventBytes, eventsData)
}

func TestPushEvents_MessageOverMaxSizeIsNotSent(t *testing.T) {
	t.Parallel()

	events := []data.Event{{Address: "addr1", Identifier: "id1"}}
	eventBytes, _ := json.Marshal(events)
	expectedMessage, _ := json.Marshal(&data.WebSocketEvent{Type: common.PushLogsAndEvents, Data: eventBytes})

	t.Run("message at the max size is sent as one message", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.MaxPushMessageSize = uint64(len(expectedMessage))
		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, err)

		err = wd.PushEvents(events)
		require.Nil(t, err)
		require.Equal(t, expectedMessage, wd.ReadSendChannel())
	})

	t.Run("message over the max size returns error and sends nothing", func(t *testing.T) {
		t.Parallel()

		args := createMockWSDispatcherArgs()
		args.MaxPushMessageSize = uint64(len(expectedMessage) - 1)
		wd, err := ws.NewTestWSDispatcher(args)
		require.Nil(t, err)

		message, err := wd.PreparePushEvents(events)
		require.ErrorIs(t, err, dispatcher.ErrPushMessageTooLarge)
		require.Nil(t, message)

		err = wd.PushEvents(events)
		require.ErrorIs(t, err, dispatcher.ErrPushMessageTooLarge)
		require.Equal(t, 0, wd.NumPendingMessages())
	})
}
