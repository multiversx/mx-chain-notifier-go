package hub

import (
	"encoding/hex"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/multiversx/mx-chain-notifier-go/process"
	"github.com/stretchr/testify/require"
)

// A block whose events message is too large for one subscriber must fail the save block request, so that the
// observer sends it again, and must not be skipped: once the message fits, the block is sent to every subscriber
func TestCommonHub_MessageTooLargeShouldStallTheBlock(t *testing.T) {
	t.Parallel()

	hub, err := NewCommonHub(createMockCommonHubArgs())
	require.Nil(t, err)

	var mut sync.Mutex
	tooLarge := true
	sentTo := make(map[uuid.UUID]int)

	okID := uuid.New()
	tooLargeID := uuid.New()
	for _, id := range []uuid.UUID{okID, tooLargeID} {
		dispatcherID := id
		hub.registerDispatcher(&mocks.DispatcherStub{
			GetIDCalled: func() uuid.UUID { return dispatcherID },
			PreparePushEventsCalled: func(_ []data.Event) ([]byte, error) {
				mut.Lock()
				defer mut.Unlock()

				if dispatcherID == tooLargeID && tooLarge {
					return nil, dispatcher.ErrPushMessageTooLarge
				}
				return []byte("message"), nil
			},
			SendPushEventsCalled: func(_ []byte) {
				mut.Lock()
				defer mut.Unlock()

				sentTo[dispatcherID]++
			},
		})
		require.Nil(t, hub.Subscribe(data.SubscribeEvent{DispatcherID: dispatcherID}))
	}

	publisher, err := process.NewPublisher(hub)
	require.Nil(t, err)
	require.Nil(t, publisher.Run())
	defer func() {
		_ = publisher.Close()
	}()

	headerHash := []byte("headerHash")
	locker := mocks.NewLockerMock()
	eventsHandler, err := process.NewEventsHandler(process.ArgsEventsHandler{
		Locker:               locker,
		Publisher:            publisher,
		StatusMetricsHandler: &mocks.StatusMetricsStub{},
		EventsInterceptor: &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{
					Hash:      "hash",
					Header:    &block.HeaderV2{Header: &block.Header{}},
					LogEvents: []data.Event{{Address: "addr1"}},
				}, nil
			},
		},
		CheckDuplicates: true,
	})
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     &block.HeaderV2{Header: &block.Header{}},
	}

	// the observer gets an error and sends the block again, nothing is sent to any subscriber
	for i := 0; i < 2; i++ {
		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.ErrorIs(t, err, dispatcher.ErrPushMessageTooLarge)
		require.Empty(t, sentTo)
		require.False(t, locker.HasKey(hex.EncodeToString(headerHash)))
	}

	// the limit is raised: the block is sent to every subscriber once
	mut.Lock()
	tooLarge = false
	mut.Unlock()

	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.Equal(t, map[uuid.UUID]int{okID: 1, tooLargeID: 1}, sentTo)
	require.True(t, locker.HasKey(hex.EncodeToString(headerHash)))
}

func TestCommonHub_CheckSaveBlockMessages(t *testing.T) {
	t.Parallel()

	hub, err := NewCommonHub(createMockCommonHubArgs())
	require.Nil(t, err)

	numSent := 0
	okID := uuid.New()
	tooLargeID := uuid.New()
	for _, id := range []uuid.UUID{okID, tooLargeID} {
		dispatcherID := id
		hub.registerDispatcher(&mocks.DispatcherStub{
			GetIDCalled: func() uuid.UUID { return dispatcherID },
			PreparePushEventsCalled: func(events []data.Event) ([]byte, error) {
				if dispatcherID == tooLargeID && len(events) > 1 {
					return nil, dispatcher.ErrPushMessageTooLarge
				}
				return []byte("message"), nil
			},
			SendPushEventsCalled: func(_ []byte) {
				numSent++
			},
		})
		require.Nil(t, hub.Subscribe(data.SubscribeEvent{DispatcherID: dispatcherID}))
	}

	err = hub.CheckSaveBlockMessages(data.SaveBlockMessages{
		Events: data.BlockEvents{Hash: "hash", Events: []data.Event{{Address: "addr1"}, {Address: "addr2"}}},
	})
	require.ErrorIs(t, err, dispatcher.ErrPushMessageTooLarge)

	err = hub.CheckSaveBlockMessages(data.SaveBlockMessages{
		Events: data.BlockEvents{Hash: "hash", Events: []data.Event{{Address: "addr1"}}},
	})
	require.Nil(t, err)

	// checking never sends anything
	require.Equal(t, 0, numSent)
}

// Without duplicates check, an execution result whose events message is too large must not make the results
// before it be sent again on every retry of the delivery
func TestCommonHub_V3ResultTooLargeShouldNotResendEarlierResults(t *testing.T) {
	t.Parallel()

	hub, err := NewCommonHub(createMockCommonHubArgs())
	require.Nil(t, err)

	var mut sync.Mutex
	tooLarge := true
	sentAddresses := make([]string, 0)

	dispatcherID := uuid.New()
	hub.registerDispatcher(&mocks.DispatcherStub{
		GetIDCalled: func() uuid.UUID { return dispatcherID },
		PreparePushEventsCalled: func(events []data.Event) ([]byte, error) {
			mut.Lock()
			defer mut.Unlock()

			if tooLarge && len(events) == 1 && events[0].Address == "addr2" {
				return nil, dispatcher.ErrPushMessageTooLarge
			}
			if len(events) == 0 {
				return []byte(""), nil
			}
			return []byte(events[0].Address), nil
		},
		SendPushEventsCalled: func(message []byte) {
			mut.Lock()
			defer mut.Unlock()

			sentAddresses = append(sentAddresses, string(message))
		},
	})
	require.Nil(t, hub.Subscribe(data.SubscribeEvent{DispatcherID: dispatcherID}))

	publisher, err := process.NewPublisher(hub)
	require.Nil(t, err)
	require.Nil(t, publisher.Run())
	defer func() {
		_ = publisher.Close()
	}()

	header := &block.HeaderV3{}
	eventsHandler, err := process.NewEventsHandler(process.ArgsEventsHandler{
		Locker:               mocks.NewLockerMock(),
		Publisher:            publisher,
		StatusMetricsHandler: &mocks.StatusMetricsStub{},
		EventsInterceptor: &mocks.EventsInterceptorStub{
			ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
				return []*data.InterceptorBlockData{
					{Hash: "execHash1", Header: header, Nonce: 1, LogEvents: []data.Event{{Address: "addr1"}}},
					{Hash: "execHash2", Header: header, Nonce: 2, LogEvents: []data.Event{{Address: "addr2"}}},
				}, nil
			},
		},
		CheckDuplicates: false,
	})
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: []byte("headerHash"),
		Header:     header,
	}

	// the observer gets an error and sends the delivery again: the first result is not sent on any try
	for i := 0; i < 3; i++ {
		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.ErrorIs(t, err, dispatcher.ErrPushMessageTooLarge)
		require.Empty(t, sentAddresses)
	}

	mut.Lock()
	tooLarge = false
	mut.Unlock()

	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.Equal(t, []string{"addr1", "addr2"}, sentAddresses)
}
