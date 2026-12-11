package ws

import (
	"fmt"
	"net/http"
	"net/netip"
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

// ipv6AddressPrefixLength is the prefix length IPv6 client addresses are counted on: a client usually controls a
// whole /64, so counting each address on its own would give it as many per-address limits as it wants
const ipv6AddressPrefixLength = 64

// ArgsWebSocketProcessor defines the argument needed to create a websocketHandler
type ArgsWebSocketProcessor struct {
	Dispatcher dispatcher.Dispatcher
	Upgrader   dispatcher.WSUpgrader
	Marshaller marshal.Marshalizer
	// MaxConnections is the maximum number of subscriber connections open at the same time; 0 selects DefaultMaxConnections
	MaxConnections uint32
	// MaxConnectionsPerAddress is the maximum number of subscriber connections open at the same time from one
	// client address, IPv6 addresses being counted per /64; 0 means no per-address limit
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
		maxConnectionsPerAddress = 0
		log.Info("WSSubscribers.MaxConnectionsPerAddress is not set, there is no per-address connections limit")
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
	clientAddress, err := wh.clientAddress(r)
	if err != nil {
		log.Warn("refused websocket connection: invalid client address",
			"remote address", r.RemoteAddr,
			"header", wh.clientAddressHeader,
			"err", err.Error(),
		)
		http.Error(w, "invalid client address", http.StatusBadRequest)
		return
	}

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

	if wh.maxConnectionsPerAddress > 0 && wh.connectionsPerAddress[clientAddress] >= wh.maxConnectionsPerAddress {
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

// clientAddress returns the key the per-address limit is counted against, or an empty key if there is no
// per-address limit. With a configured header, the address is the last value of that header: a proxy appends the
// address it received the request from, so the last value is the one set by the trusted proxy in front of the
// notifier, and the earlier ones can be forged by the client. A header value that is not an IP address, with or
// without a port, is an error. Without a header, or if the header is missing, the address is the TCP peer.
// An IPv4 address is its own key, and an IPv6 address is counted on its /64 prefix.
func (wh *websocketProcessor) clientAddress(r *http.Request) (string, error) {
	if wh.maxConnectionsPerAddress == 0 {
		return "", nil
	}

	if wh.clientAddressHeader != "" {
		values := r.Header.Values(wh.clientAddressHeader)
		if len(values) > 0 {
			parts := strings.Split(values[len(values)-1], ",")
			value := strings.TrimSpace(parts[len(parts)-1])
			if value != "" {
				addr, err := parseClientAddress(value)
				if err != nil {
					return "", fmt.Errorf("%w in header %s: %s", ErrInvalidClientAddress, wh.clientAddressHeader, value)
				}

				return addressKey(addr), nil
			}
		}
	}

	addr, err := parseClientAddress(r.RemoteAddr)
	if err != nil {
		// the TCP peer is not chosen by the client, so it is counted as it is
		return r.RemoteAddr, nil
	}

	return addressKey(addr), nil
}

// parseClientAddress parses an IP address, with or without a port, such as "203.0.113.8", "203.0.113.8:40001",
// "2001:db8::1" or "[2001:db8::1]:40001"
func parseClientAddress(value string) (netip.Addr, error) {
	addr, err := netip.ParseAddr(value)
	if err == nil {
		return addr, nil
	}

	addrPort, errAddrPort := netip.ParseAddrPort(value)
	if errAddrPort == nil {
		return addrPort.Addr(), nil
	}

	return netip.ParseAddr(strings.TrimSuffix(strings.TrimPrefix(value, "["), "]"))
}

func addressKey(addr netip.Addr) string {
	addr = addr.Unmap().WithZone("")
	if addr.Is4() {
		return addr.String()
	}

	prefix, err := addr.Prefix(ipv6AddressPrefixLength)
	if err != nil {
		return addr.String()
	}

	return prefix.String()
}

// IsInterfaceNil returns true if there is no value under the interface
func (wh *websocketProcessor) IsInterfaceNil() bool {
	return wh == nil
}
