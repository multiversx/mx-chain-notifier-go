package ws

import (
	"net/http"
	"sync/atomic"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/marshal"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
)

// DefaultMaxConnections is the maximum number of subscriber connections open at the same time
// when no other value is configured
const DefaultMaxConnections = 1000

// ArgsWebSocketProcessor defines the argument needed to create a websocketHandler
type ArgsWebSocketProcessor struct {
	Dispatcher dispatcher.Dispatcher
	Upgrader   dispatcher.WSUpgrader
	Marshaller marshal.Marshalizer
	// MaxConnections is the maximum number of subscriber connections open at the same time; 0 selects DefaultMaxConnections
	MaxConnections uint32
}

type websocketProcessor struct {
	dispatcher     dispatcher.Dispatcher
	upgrader       dispatcher.WSUpgrader
	marshaller     marshal.Marshalizer
	maxConnections int64
	numConnections atomic.Int64
}

// NewWebSocketProcessor creates a new websocketProcessor component
func NewWebSocketProcessor(args ArgsWebSocketProcessor) (*websocketProcessor, error) {
	err := checkArgs(args)
	if err != nil {
		return nil, err
	}

	maxConnections := int64(args.MaxConnections)
	if maxConnections == 0 {
		maxConnections = DefaultMaxConnections
	}

	return &websocketProcessor{
		dispatcher:     args.Dispatcher,
		upgrader:       args.Upgrader,
		marshaller:     args.Marshaller,
		maxConnections: maxConnections,
	}, nil
}

func checkArgs(args ArgsWebSocketProcessor) error {
	if check.IfNil(args.Dispatcher) {
		return ErrNilDispatcher
	}
	if args.Upgrader == nil {
		return ErrNilWSUpgrader
	}
	if check.IfNil(args.Marshaller) {
		return common.ErrNilMarshaller
	}

	return nil
}

// ServeHTTP is the entry point used by a http server to serve the websocket upgrader
// A connection over the limit is refused with HTTP 503 before the WebSocket upgrade
func (wh *websocketProcessor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !wh.tryReserveConnection() {
		log.Warn("refused websocket connection: too many connections",
			"remote address", r.RemoteAddr,
			"max", wh.maxConnections,
		)
		http.Error(w, "too many connections", http.StatusServiceUnavailable)
		return
	}

	conn, err := wh.upgrader.Upgrade(w, r, nil)
	if err != nil {
		wh.releaseConnection()
		log.Debug("failed upgrading connection", "remote address", r.RemoteAddr, "err", err.Error())
		return
	}

	args := argsWebSocketDispatcher{
		Dispatcher: wh.dispatcher,
		Conn:       conn,
		Marshaller: wh.marshaller,
	}
	wsDispatcher, err := newWebSocketDispatcher(args)
	if err != nil {
		wh.releaseConnection()
		log.Error("failed creating a new websocket dispatcher", "err", err.Error())
		if errClose := conn.Close(); errClose != nil {
			log.Debug("failed to close websocket connection", "err", errClose.Error())
		}
		return
	}
	wsDispatcher.dispatcher.RegisterEvent(wsDispatcher)

	go wsDispatcher.writePump()
	go func() {
		// readPump returns once the connection is closed and the dispatcher unregistered
		defer wh.releaseConnection()
		wsDispatcher.readPump()
	}()
}

func (wh *websocketProcessor) tryReserveConnection() bool {
	if wh.numConnections.Add(1) > wh.maxConnections {
		wh.numConnections.Add(-1)
		return false
	}

	return true
}

func (wh *websocketProcessor) releaseConnection() {
	wh.numConnections.Add(-1)
}

// IsInterfaceNil returns true if there is no value under the interface
func (wh *websocketProcessor) IsInterfaceNil() bool {
	return wh == nil
}
