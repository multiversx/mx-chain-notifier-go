package ws_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/core/mock"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher/ws"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createMockArgsWSHandler() ws.ArgsWebSocketProcessor {
	return ws.ArgsWebSocketProcessor{
		Dispatcher: &mocks.HubStub{},
		Upgrader:   &mocks.WSUpgraderStub{},
		Marshaller: &mock.MarshalizerMock{},
	}
}

func TestNewWebSocketHandler(t *testing.T) {
	t.Parallel()

	t.Run("nil dispatcher handler", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsWSHandler()
		args.Dispatcher = nil

		wh, err := ws.NewWebSocketProcessor(args)
		require.True(t, check.IfNil(wh))
		assert.Equal(t, ws.ErrNilDispatcher, err)
	})

	t.Run("nil ws upgrader", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsWSHandler()
		args.Upgrader = nil

		wh, err := ws.NewWebSocketProcessor(args)
		require.True(t, check.IfNil(wh))
		assert.Equal(t, ws.ErrNilWSUpgrader, err)
	})

	t.Run("nil marshaller", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsWSHandler()
		args.Marshaller = nil

		wh, err := ws.NewWebSocketProcessor(args)
		require.True(t, check.IfNil(wh))
		assert.Equal(t, common.ErrNilMarshaller, err)
	})

	t.Run("should work", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsWSHandler()
		wh, err := ws.NewWebSocketProcessor(args)
		require.False(t, check.IfNil(wh))
		require.Nil(t, err)
	})
}

func TestWebSocketHandler_ServeHTTPEnforcesMaxConnections(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	numUpgrades := atomic.Int32{}
	numUnregistered := atomic.Int32{}

	args := createMockArgsWSHandler()
	args.MaxConnections = 2
	args.Dispatcher = &mocks.HubStub{
		UnregisterEventCalled: func(_ dispatcher.EventDispatcher) {
			numUnregistered.Add(1)
		},
	}
	args.Upgrader = &mocks.WSUpgraderStub{
		UpgradeCalled: func(_ http.ResponseWriter, _ *http.Request, _ http.Header) (dispatcher.WSConnection, error) {
			numUpgrades.Add(1)
			return &mocks.WSConnStub{
				ReadMessageCalled: func() (int, []byte, error) {
					<-release
					return 0, nil, errors.New("connection closed")
				},
			}, nil
		},
	}

	wh, err := ws.NewWebSocketProcessor(args)
	require.Nil(t, err)

	serve := func() int {
		recorder := httptest.NewRecorder()
		wh.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/hub/ws", nil))
		return recorder.Code
	}

	require.Equal(t, http.StatusOK, serve())
	require.Equal(t, http.StatusOK, serve())

	// over the limit: refused before the upgrade
	require.Equal(t, http.StatusServiceUnavailable, serve())
	require.Equal(t, int32(2), numUpgrades.Load())

	// closing the open connections frees their slots
	close(release)
	require.Eventually(t, func() bool { return numUnregistered.Load() == 2 }, time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return serve() == http.StatusOK }, time.Second, time.Millisecond)
	require.Equal(t, int32(3), numUpgrades.Load())
}

func TestWebSocketHandler_FailedUpgradeFreesTheSlot(t *testing.T) {
	t.Parallel()

	numUpgrades := atomic.Int32{}
	args := createMockArgsWSHandler()
	args.MaxConnections = 1
	args.Upgrader = &mocks.WSUpgraderStub{
		UpgradeCalled: func(_ http.ResponseWriter, _ *http.Request, _ http.Header) (dispatcher.WSConnection, error) {
			numUpgrades.Add(1)
			return nil, errors.New("upgrade failed")
		},
	}

	wh, err := ws.NewWebSocketProcessor(args)
	require.Nil(t, err)

	for i := 0; i < 3; i++ {
		wh.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/hub/ws", nil))
	}
	require.Equal(t, int32(3), numUpgrades.Load())
}
