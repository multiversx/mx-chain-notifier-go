package factory

import (
	"fmt"

	"github.com/multiversx/mx-chain-communication-go/websocket"
	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/pubkeyConverter"
	"github.com/multiversx/mx-chain-core-go/hashing/blake2b"
	"github.com/multiversx/mx-chain-core-go/marshal"
	logger "github.com/multiversx/mx-chain-logger-go"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/process"
	"github.com/multiversx/mx-chain-notifier-go/process/blockdata"
	"github.com/multiversx/mx-chain-notifier-go/process/preprocess"
	"github.com/multiversx/mx-chain-notifier-go/rabbitmq"
)

var log = logger.GetOrCreate("factory")

const bech32PubkeyConverterType = "bech32"

// CreateEventsInterceptor will create the events interceptor
func CreateEventsInterceptor(cfg config.GeneralConfig) (process.EventsInterceptor, error) {
	pubKeyConverter, err := getPubKeyConverter(cfg)
	if err != nil {
		return nil, err
	}

	argsEventsInterceptor := process.ArgsEventsInterceptor{
		PubKeyConverter:      pubKeyConverter,
		WithReadStateChanges: cfg.WithReadStateChanges,
	}

	return process.NewEventsInterceptor(argsEventsInterceptor)
}

// CreateBlockDataPreparer will create the component that prepares the block data, as the elasticsearch indexer
// does. It returns nil if the block data is not published: it is published only to rabbitMQ
func CreateBlockDataPreparer(publisherType string, cfg config.MainConfig) (process.BlockDataPreparer, error) {
	if !cfg.BlockData.Enabled {
		return nil, nil
	}
	if publisherType != common.MessageQueuePublisherType {
		log.Warn("block data is enabled, but it is published only to rabbitMQ, it will not be prepared", "publisher type", publisherType)
		return nil, nil
	}
	if cfg.RabbitMQ.BlockDataExchange.Name == "" {
		return nil, fmt.Errorf("%w for BlockDataExchange", rabbitmq.ErrInvalidRabbitMqExchangeName)
	}

	pubKeyConverter, err := getPubKeyConverter(cfg.General)
	if err != nil {
		return nil, err
	}

	// the node marshals the transactions and the receipts with gogo protobuf and hashes them with blake2b
	return blockdata.NewBlockDataPreparer(blockdata.ArgsBlockDataPreparer{
		PubKeyConverter:                     pubKeyConverter,
		Hasher:                              blake2b.NewBlake2b(),
		Marshaller:                          &marshal.GogoProtoMarshalizer{},
		Denomination:                        cfg.BlockData.Denomination,
		RelayedTransactionsV1V2DisableEpoch: cfg.BlockData.RelayedTransactionsV1V2DisableEpoch,
	})
}

func getPubKeyConverter(cfg config.GeneralConfig) (core.PubkeyConverter, error) {
	switch cfg.AddressConverter.Type {
	case bech32PubkeyConverterType:
		return pubkeyConverter.NewBech32PubkeyConverter(cfg.AddressConverter.Length, cfg.AddressConverter.Prefix)
	default:
		return nil, common.ErrInvalidPubKeyConverterType
	}
}

// CreatePayloadHandler will create a new instance of payload handler
func CreatePayloadHandler(marshaller marshal.Marshalizer, facade process.EventsFacadeHandler) (websocket.PayloadHandler, error) {
	dataPreProcessorArgs := preprocess.ArgsEventsPreProcessor{
		Marshaller: marshaller,
		Facade:     facade,
	}
	dataPreProcessors, err := createEventsDataPreProcessors(dataPreProcessorArgs)
	if err != nil {
		return nil, err
	}

	payloadHandler, err := process.NewPayloadHandler(dataPreProcessors)
	if err != nil {
		return nil, err
	}

	return payloadHandler, nil
}

func createEventsDataPreProcessors(dataPreProcessorArgs preprocess.ArgsEventsPreProcessor) (map[uint32]process.DataProcessor, error) {
	eventsProcessors := make(map[uint32]process.DataProcessor)

	eventsProcessorV0, err := preprocess.NewEventsPreProcessorV0(dataPreProcessorArgs)
	if err != nil {
		return nil, err
	}
	eventsProcessors[common.PayloadV0] = eventsProcessorV0

	eventsProcessorV1, err := preprocess.NewEventsPreProcessorV1(dataPreProcessorArgs)
	if err != nil {
		return nil, err
	}
	eventsProcessors[common.PayloadV1] = eventsProcessorV1

	return eventsProcessors, nil
}
