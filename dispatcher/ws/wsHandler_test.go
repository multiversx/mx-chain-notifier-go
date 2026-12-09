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

func createWSHandlerWithOpenConnections(t *testing.T, args ws.ArgsWebSocketProcessor, release chan struct{}) http.Handler {
	args.Upgrader = &mocks.WSUpgraderStub{
		UpgradeCalled: func(_ http.ResponseWriter, _ *http.Request, _ http.Header) (dispatcher.WSConnection, error) {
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

	return wh
}

func serveFrom(handler http.Handler, remoteAddr string, header http.Header) int {
	request := httptest.NewRequest(http.MethodGet, "/hub/ws", nil)
	request.RemoteAddr = remoteAddr
	for key, values := range header {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder.Code
}

func TestWebSocketHandler_ServeHTTPEnforcesMaxConnectionsPerAddress(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	defer close(release)

	args := createMockArgsWSHandler()
	args.MaxConnections = 10
	args.MaxConnectionsPerAddress = 2
	wh := createWSHandlerWithOpenConnections(t, args, release)

	require.Equal(t, http.StatusOK, serveFrom(wh, "10.0.0.1:1000", nil))
	require.Equal(t, http.StatusOK, serveFrom(wh, "10.0.0.1:1001", nil))

	// the same address, from another port, is over its limit
	require.Equal(t, http.StatusTooManyRequests, serveFrom(wh, "10.0.0.1:1002", nil))

	// other addresses are not affected
	require.Equal(t, http.StatusOK, serveFrom(wh, "10.0.0.2:1000", nil))
}

func TestWebSocketHandler_PerAddressSlotIsFreedOnClose(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	numUnregistered := atomic.Int32{}

	args := createMockArgsWSHandler()
	args.MaxConnectionsPerAddress = 1
	args.Dispatcher = &mocks.HubStub{
		UnregisterEventCalled: func(_ dispatcher.EventDispatcher) {
			numUnregistered.Add(1)
		},
	}
	wh := createWSHandlerWithOpenConnections(t, args, release)

	require.Equal(t, http.StatusOK, serveFrom(wh, "10.0.0.1:1000", nil))
	require.Equal(t, http.StatusTooManyRequests, serveFrom(wh, "10.0.0.1:1001", nil))

	close(release)
	require.Eventually(t, func() bool { return numUnregistered.Load() == 1 }, time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return serveFrom(wh, "10.0.0.1:1002", nil) == http.StatusOK }, time.Second, time.Millisecond)
}

func TestWebSocketHandler_ClientAddressHeader(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	defer close(release)

	args := createMockArgsWSHandler()
	args.MaxConnectionsPerAddress = 1
	args.ClientAddressHeader = "X-Forwarded-For"
	wh := createWSHandlerWithOpenConnections(t, args, release)

	proxyAddress := "10.0.0.100:5000"
	forwardedFor := func(value string) http.Header {
		return http.Header{"X-Forwarded-For": []string{value}}
	}

	// every request comes from the proxy, but the clients are told apart by the header
	require.Equal(t, http.StatusOK, serveFrom(wh, proxyAddress, forwardedFor("1.1.1.1")))
	require.Equal(t, http.StatusOK, serveFrom(wh, proxyAddress, forwardedFor("2.2.2.2")))

	// the last value is the one the proxy set: values the client added in front of it do not count
	require.Equal(t, http.StatusTooManyRequests, serveFrom(wh, proxyAddress, forwardedFor("9.9.9.9, 1.1.1.1")))

	// a request without the header is counted against the TCP peer
	require.Equal(t, http.StatusOK, serveFrom(wh, proxyAddress, nil))
	require.Equal(t, http.StatusTooManyRequests, serveFrom(wh, proxyAddress, nil))
}
