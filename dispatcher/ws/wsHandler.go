package ws

import (
	"net"
	"net/http"
	"strings"
	"sync"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/marshal"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
)

// DefaultMaxConnections is the maximum number of subscriber connections open at the same time
// when no other value is configured
const DefaultMaxConnections = 1000

// DefaultMaxConnectionsPerAddress is the maximum number of subscriber connections open at the same time
// from one client address when no other value is configured
const DefaultMaxConnectionsPerAddress = 100

// ArgsWebSocketProcessor defines the argument needed to create a websocketHandler
type ArgsWebSocketProcessor struct {
	Dispatcher dispatcher.Dispatcher
	Upgrader   dispatcher.WSUpgrader
	Marshaller marshal.Marshalizer
	// MaxConnections is the maximum number of subscriber connections open at the same time; 0 selects DefaultMaxConnections
	MaxConnections uint32
	// MaxConnectionsPerAddress is the maximum number of subscriber connections open at the same time from one
	// client address; 0 selects DefaultMaxConnectionsPerAddress
	MaxConnectionsPerAddress uint32
	// ClientAddressHeader is the header, set by a trusted reverse proxy, that holds the client address, such as
	// X-Forwarded-For or X-Real-IP. Empty means the address of the TCP peer is used
	ClientAddressHeader string
	// MaxPushMessageSize is the max size of the events message of one block sent to one subscriber;
	// 0 selects DefaultMaxPushMessageSize
	MaxPushMessageSize uint64
}

type websocketProcessor struct {
	dispatcher               dispatcher.Dispatcher
	upgrader                 dispatcher.WSUpgrader
	marshaller               marshal.Marshalizer
	maxConnections           int
	maxConnectionsPerAddress int
	clientAddressHeader      string
	maxPushMessageSize       uint64

	mutConnections        sync.Mutex
	numConnections        int
	connectionsPerAddress map[string]int
}

// NewWebSocketProcessor creates a new websocketProcessor component
func NewWebSocketProcessor(args ArgsWebSocketProcessor) (*websocketProcessor, error) {
	err := checkArgs(args)
	if err != nil {
		return nil, err
	}

	maxConnections := int(args.MaxConnections)
	if maxConnections <= 0 {
		maxConnections = DefaultMaxConnections
		log.Warn("WSSubscribers.MaxConnections is not set, using the default", "max connections", maxConnections)
	}
	maxConnectionsPerAddress := int(args.MaxConnectionsPerAddress)
	if maxConnectionsPerAddress <= 0 {
		maxConnectionsPerAddress = DefaultMaxConnectionsPerAddress
		log.Warn("WSSubscribers.MaxConnectionsPerAddress is not set, using the default",
			"max connections per address", maxConnectionsPerAddress)
	}
	maxPushMessageSize := args.MaxPushMessageSize
	if maxPushMessageSize == 0 {
		maxPushMessageSize = DefaultMaxPushMessageSize
		log.Warn("WSSubscribers.MaxPushMessageSizeInBytes is not set, using the default",
			"max push message size", maxPushMessageSize)
	}
	clientAddressHeader := strings.TrimSpace(args.ClientAddressHeader)
	log.Info("websocket subscribers limits",
		"max connections", maxConnections,
		"max connections per address", maxConnectionsPerAddress,
		"client address header", clientAddressHeader,
		"max push message size", maxPushMessageSize,
	)

	return &websocketProcessor{
		dispatcher:               args.Dispatcher,
		upgrader:                 args.Upgrader,
		marshaller:               args.Marshaller,
		maxConnections:           maxConnections,
		maxConnectionsPerAddress: maxConnectionsPerAddress,
		clientAddressHeader:      clientAddressHeader,
		maxPushMessageSize:       maxPushMessageSize,
		connectionsPerAddress:    make(map[string]int),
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
// A connection over the global limit is refused with HTTP 503, and one over the limit of its client address
// with HTTP 429, both before the WebSocket upgrade
func (wh *websocketProcessor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	clientAddress := wh.clientAddress(r)
	status := wh.tryReserveConnection(clientAddress)
	if status != http.StatusOK {
		log.Warn("refused websocket connection: too many connections",
			"client address", clientAddress,
			"max", wh.maxConnections,
			"max per address", wh.maxConnectionsPerAddress,
			"status", status,
		)
		http.Error(w, "too many connections", status)
		return
	}

	conn, err := wh.upgrader.Upgrade(w, r, nil)
	if err != nil {
		wh.releaseConnection(clientAddress)
		log.Debug("failed upgrading connection", "remote address", r.RemoteAddr, "err", err.Error())
		return
	}

	args := argsWebSocketDispatcher{
		Dispatcher:         wh.dispatcher,
		Conn:               conn,
		Marshaller:         wh.marshaller,
		MaxPushMessageSize: wh.maxPushMessageSize,
	}
	wsDispatcher, err := newWebSocketDispatcher(args)
	if err != nil {
		wh.releaseConnection(clientAddress)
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
		defer wh.releaseConnection(clientAddress)
		wsDispatcher.readPump()
	}()
}

// tryReserveConnection reserves a connection slot for the client address. It returns http.StatusOK if the slot
// was reserved, or the status to refuse the connection with
func (wh *websocketProcessor) tryReserveConnection(clientAddress string) int {
	wh.mutConnections.Lock()
	defer wh.mutConnections.Unlock()

	if wh.connectionsPerAddress[clientAddress] >= wh.maxConnectionsPerAddress {
		return http.StatusTooManyRequests
	}
	if wh.numConnections >= wh.maxConnections {
		return http.StatusServiceUnavailable
	}

	wh.numConnections++
	wh.connectionsPerAddress[clientAddress]++

	return http.StatusOK
}

func (wh *websocketProcessor) releaseConnection(clientAddress string) {
	wh.mutConnections.Lock()
	defer wh.mutConnections.Unlock()

	wh.numConnections--
	wh.connectionsPerAddress[clientAddress]--
	if wh.connectionsPerAddress[clientAddress] <= 0 {
		delete(wh.connectionsPerAddress, clientAddress)
	}
}

// clientAddress returns the address the per-address limit is counted against. With a configured header, it
// is the last value of that header: a proxy appends the address it received the request from, so the last
// value is the one set by the trusted proxy in front of the notifier, and the earlier ones can be forged by
// the client. Without a header, or if the header is missing, it is the host of the TCP peer
func (wh *websocketProcessor) clientAddress(r *http.Request) string {
	if wh.clientAddressHeader != "" {
		values := r.Header.Values(wh.clientAddressHeader)
		if len(values) > 0 {
			parts := strings.Split(values[len(values)-1], ",")
			address := strings.TrimSpace(parts[len(parts)-1])
			if address != "" {
				return address
			}
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

// IsInterfaceNil returns true if there is no value under the interface
func (wh *websocketProcessor) IsInterfaceNil() bool {
	return wh == nil
}
