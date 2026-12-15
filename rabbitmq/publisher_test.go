package rabbitmq_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/core/mock"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/multiversx/mx-chain-notifier-go/rabbitmq"
	"github.com/streadway/amqp"
	"github.com/stretchr/testify/require"
)

func createMockArgsRabbitMqPublisher() rabbitmq.ArgsRabbitMqPublisher {
	return rabbitmq.ArgsRabbitMqPublisher{
		Client: &mocks.RabbitClientStub{},
		Config: config.RabbitMQConfig{
			EventsExchange: config.RabbitMQExchangeConfig{
				Name: "allevents",
				Type: "fanout",
			},
			RevertEventsExchange: config.RabbitMQExchangeConfig{
				Name: "revert",
				Type: "fanout",
			},
			FinalizedEventsExchange: config.RabbitMQExchangeConfig{
				Name: "finalized",
				Type: "fanout",
			},
			BlockTxsExchange: config.RabbitMQExchangeConfig{
				Name: "blocktxs",
				Type: "fanout",
			},
			BlockScrsExchange: config.RabbitMQExchangeConfig{
				Name: "blockscrs",
				Type: "fanout",
			},
			BlockEventsExchange: config.RabbitMQExchangeConfig{
				Name: "blockeventswithorder",
				Type: "fanout",
			},
			StateAccessesExchange: config.RabbitMQExchangeConfig{
				Name: "stateAccesses",
				Type: "fanout",
			},
		},
		Marshaller: &mock.MarshalizerMock{},
	}
}

func TestRabbitMqPublisher(t *testing.T) {
	t.Parallel()

	t.Run("nil rabbitmq client", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Client = nil

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.Equal(t, rabbitmq.ErrNilRabbitMqClient, err)
	})

	t.Run("nil marshaller", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Marshaller = nil

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.Equal(t, common.ErrNilMarshaller, err)
	})

	t.Run("invalid events exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.EventsExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid revert exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.RevertEventsExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid finalized exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.FinalizedEventsExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid txs exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.BlockTxsExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid scrs exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.BlockScrsExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid state accesses exchange name", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.StateAccessesExchange.Name = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("invalid state accesses exchange type", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.StateAccessesExchange.Type = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))
	})

	t.Run("invalid exchange type", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.EventsExchange.Type = ""

		client, err := rabbitmq.NewRabbitMqPublisher(args)

		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))

		args.Config.RevertEventsExchange.Type = ""
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))

		args.Config.FinalizedEventsExchange.Type = ""
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))

		args.Config.BlockTxsExchange.Type = ""
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))

		args.Config.BlockScrsExchange.Type = ""
		require.True(t, check.IfNil(client))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))
	})

	t.Run("should work", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()

		wasCalled := false
		args.Client = &mocks.RabbitClientStub{
			ExchangeDeclareCalled: func(name, kind string) error {
				wasCalled = true
				return nil
			},
		}

		client, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)
		require.NotNil(t, client)
		require.True(t, wasCalled)
	})
}

func TestPublish(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.Publish(data.BlockEvents{})

	require.True(t, wasCalled)
}

func TestPublishRevert(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishRevert(data.RevertBlock{})

	require.True(t, wasCalled)
}

func TestBroadcastFinalized(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishFinalized(data.FinalizedBlock{})

	require.True(t, wasCalled)
}

func TestBroadcastTxs(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishTxs(data.BlockTxs{})

	require.True(t, wasCalled)
}

func TestBroadcastScrs(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishScrs(data.BlockScrs{})

	require.True(t, wasCalled)
}

func TestBroadcastBlockEventsWithOrder(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishBlockEventsWithOrder(data.BlockEventsWithOrder{})

	require.True(t, wasCalled)
}

func TestBroadcastBlockStateAccesses(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
			wasCalled = true
			return nil
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.PublishStateAccesses(data.BlockStateAccesses{})

	require.True(t, wasCalled)
}

func TestClose(t *testing.T) {
	t.Parallel()

	wasCalled := false
	client := &mocks.RabbitClientStub{
		CloseCalled: func() {
			wasCalled = true
		},
	}

	args := createMockArgsRabbitMqPublisher()
	args.Client = client

	rabbitmq, err := rabbitmq.NewRabbitMqPublisher(args)
	require.Nil(t, err)

	rabbitmq.Close()
	require.True(t, wasCalled)
}

func TestPublish_ErrorsAndMaxMessageSize(t *testing.T) {
	t.Parallel()

	t.Run("message over max size should not be published", func(t *testing.T) {
		t.Parallel()

		wasCalled := false
		args := createMockArgsRabbitMqPublisher()
		args.Config.MaxMessageSizeInBytes = 10
		args.Client = &mocks.RabbitClientStub{
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				wasCalled = true
				return nil
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		err = publisher.Publish(data.BlockEvents{Hash: "a hash which is long enough"})
		require.True(t, errors.Is(err, common.ErrPayloadTooLarge))
		require.False(t, wasCalled)
	})

	t.Run("zero max size means no limit", func(t *testing.T) {
		t.Parallel()

		var publishedSize int
		args := createMockArgsRabbitMqPublisher()
		args.Config.MaxMessageSizeInBytes = 0
		args.Client = &mocks.RabbitClientStub{
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				publishedSize = len(msg.Body)
				return nil
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		messages := data.SaveBlockMessages{
			Events: data.BlockEvents{Hash: strings.Repeat("a", 20*1024*1024)},
		}
		err = publisher.CheckSaveBlockMessages(messages)
		require.Nil(t, err)

		err = publisher.Publish(messages.Events)
		require.Nil(t, err)
		require.Greater(t, publishedSize, 20*1024*1024)
	})

	t.Run("client error should be returned", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Client = &mocks.RabbitClientStub{
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				return rabbitmq.ErrClientClosed
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		err = publisher.PublishTxs(data.BlockTxs{})
		require.Equal(t, rabbitmq.ErrClientClosed, err)
	})
}

func TestCheckSaveBlockMessages(t *testing.T) {
	t.Parallel()

	t.Run("all messages within max size should pass", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		err = publisher.CheckSaveBlockMessages(data.SaveBlockMessages{})
		require.Nil(t, err)
	})

	t.Run("one message over max size should fail without publishing", func(t *testing.T) {
		t.Parallel()

		wasCalled := false
		args := createMockArgsRabbitMqPublisher()
		args.Config.MaxMessageSizeInBytes = 200
		args.Client = &mocks.RabbitClientStub{
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				wasCalled = true
				return nil
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		// only the events with order message exceeds the limit
		err = publisher.CheckSaveBlockMessages(data.SaveBlockMessages{
			EventsWithOrder: data.BlockEventsWithOrder{
				Hash: strings.Repeat("a", 300),
			},
		})
		require.True(t, errors.Is(err, common.ErrPayloadTooLarge))
		require.Contains(t, err.Error(), args.Config.BlockEventsExchange.Name)
		require.False(t, wasCalled)
	})

	t.Run("marshal error should be returned", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("marshal error")
		args := createMockArgsRabbitMqPublisher()
		args.Marshaller = &mock.MarshalizerStub{
			MarshalCalled: func(obj interface{}) ([]byte, error) {
				return nil, expectedErr
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		err = publisher.CheckSaveBlockMessages(data.SaveBlockMessages{})
		require.Equal(t, expectedErr, err)
	})
}

func TestBlockDataExchange(t *testing.T) {
	t.Parallel()

	t.Run("no block data exchange, should not declare it and publish should fail", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		declared := make([]string, 0)
		args.Client = &mocks.RabbitClientStub{
			ExchangeDeclareCalled: func(name, kind string) error {
				declared = append(declared, name)
				return nil
			},
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				require.Fail(t, "should have not been called")
				return nil
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)
		require.Len(t, declared, 7)

		err = publisher.PublishBlockData(data.BlockData{})
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
	})

	t.Run("block data exchange without type should fail", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.BlockDataExchange.Name = "blockData"

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.True(t, check.IfNil(publisher))
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeType))
	})

	t.Run("should declare the exchange and publish to it", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.BlockDataExchange = config.RabbitMQExchangeConfig{Name: "blockData", Type: "fanout"}
		declared := make([]string, 0)
		publishedExchange := ""
		args.Client = &mocks.RabbitClientStub{
			ExchangeDeclareCalled: func(name, kind string) error {
				declared = append(declared, name)
				return nil
			},
			PublishCalled: func(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
				publishedExchange = exchange
				return nil
			},
		}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)
		require.Contains(t, declared, "blockData")

		err = publisher.PublishBlockData(data.BlockData{BlockHash: "hash"})
		require.Nil(t, err)
		require.Equal(t, "blockData", publishedExchange)
	})

	t.Run("block data over max size should fail the check", func(t *testing.T) {
		t.Parallel()

		args := createMockArgsRabbitMqPublisher()
		args.Config.MaxMessageSizeInBytes = 200
		args.Config.BlockDataExchange = config.RabbitMQExchangeConfig{Name: "blockData", Type: "fanout"}

		publisher, err := rabbitmq.NewRabbitMqPublisher(args)
		require.Nil(t, err)

		err = publisher.CheckSaveBlockMessages(data.SaveBlockMessages{
			BlockData: &data.BlockData{BlockHash: strings.Repeat("a", 300)},
		})
		require.True(t, errors.Is(err, common.ErrPayloadTooLarge))
		require.Contains(t, err.Error(), "blockData")
	})
}
