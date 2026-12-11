package factory

import (
	"github.com/multiversx/mx-chain-communication-go/websocket/data"
	factoryHost "github.com/multiversx/mx-chain-communication-go/websocket/factory"
	"github.com/multiversx/mx-chain-core-go/marshal"
	marshalFactory "github.com/multiversx/mx-chain-core-go/marshal/factory"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/disabled"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher/ws"
	"github.com/multiversx/mx-chain-notifier-go/process"
)

const (
	readBufferSize  = 1024
	writeBufferSize = 1024
)

// CreateWSHandler creates websocket handler component based on api type
func CreateWSHandler(
	apiType string,
	wsDispatcher dispatcher.Dispatcher,
	marshaller marshal.Marshalizer,
	wsSubscribersConfig config.WSSubscribersConfig,
) (dispatcher.WSHandler, error) {
	switch apiType {
	case common.MessageQueuePublisherType:
		return &disabled.WSHandler{}, nil
	case common.WSPublisherType:
		return createWSHandler(wsDispatcher, marshaller, wsSubscribersConfig)
	default:
		return nil, common.ErrInvalidAPIType
	}
}

func createWSHandler(
	wsDispatcher dispatcher.Dispatcher,
	marshaller marshal.Marshalizer,
	wsSubscribersConfig config.WSSubscribersConfig,
) (dispatcher.WSHandler, error) {
	upgrader, err := ws.NewWSUpgraderWrapper(readBufferSize, writeBufferSize)
	if err != nil {
		return nil, err
	}

	args := ws.ArgsWebSocketProcessor{
		Dispatcher:               wsDispatcher,
		Upgrader:                 upgrader,
		Marshaller:               marshaller,
		MaxConnections:           wsSubscribersConfig.MaxConnections,
		MaxConnectionsPerAddress: wsSubscribersConfig.MaxConnectionsPerAddress,
		ClientAddressHeader:      wsSubscribersConfig.ClientAddressHeader,
		MaxPushMessageSize:       wsSubscribersConfig.MaxPushMessageSizeInBytes,
	}
	return ws.NewWebSocketProcessor(args)
}

// CreateWSObserverConnector will create the web socket connector for observer node communication
func CreateWSObserverConnector(
	config config.WebSocketConfig,
	facade process.EventsFacadeHandler,
) (process.WSClient, error) {
	if config.Enabled {
		return createWsObsConnector(config, facade)
	}

	return &disabled.WSHandler{}, nil
}

func createWsObsConnector(
	config config.WebSocketConfig,
	facade process.EventsFacadeHandler,
) (process.WSClient, error) {
	err := checkWSObsConnectorConfig(config)
	if err != nil {
		return nil, err
	}

	marshaller, err := marshalFactory.NewMarshalizer(config.DataMarshallerType)
	if err != nil {
		return nil, err
	}

	host, err := createWsHost(config, marshaller)
	if err != nil {
		return nil, err
	}

	payloadHandler, err := CreatePayloadHandler(marshaller, facade)
	if err != nil {
		return nil, err
	}

	err = host.SetPayloadHandler(payloadHandler)
	if err != nil {
		return nil, err
	}

	return host, nil
}

// checkWSObsConnectorConfig makes sure that a payload which fails to be processed is not acknowledged, so that
// the observer sends it again instead of moving on, and its events are not lost
func checkWSObsConnectorConfig(config config.WebSocketConfig) error {
	if !config.BlockingAckOnError {
		return common.ErrNonBlockingAckOnError
	}

	if config.Mode == data.ModeClient {
		// with the observer as server, a payload that is not acknowledged is not sent again: the observer's
		// server logs the failure and moves on, whatever this notifier does
		log.Warn("WebSocketConnector is in client mode: the observer node is the server and does not resend a " +
			"payload that failed to be processed, so its events can be lost. Use server mode to avoid it")
	}

	return nil
}

func createWsHost(wsConfig config.WebSocketConfig, wsMarshaller marshal.Marshalizer) (factoryHost.FullDuplexHost, error) {
	return factoryHost.CreateWebSocketHost(factoryHost.ArgsWebSocketHost{
		WebSocketConfig: data.WebSocketConfig{
			URL:                        wsConfig.URL,
			WithAcknowledge:            wsConfig.WithAcknowledge,
			Mode:                       wsConfig.Mode,
			RetryDurationInSec:         int(wsConfig.RetryDurationInSec),
			BlockingAckOnError:         wsConfig.BlockingAckOnError,
			AcknowledgeTimeoutInSec:    wsConfig.AcknowledgeTimeoutInSec,
			DropMessagesIfNoConnection: wsConfig.DropMessagesIfNoConnection,
		},
		Marshaller: wsMarshaller,
		Log:        log,
	})
}
