package factory

import (
	"errors"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/rabbitmq"
	"github.com/stretchr/testify/require"
)

func createBlockDataConfig() config.MainConfig {
	return config.MainConfig{
		General: config.GeneralConfig{
			AddressConverter: config.AddressConverterConfig{
				Type:   "bech32",
				Prefix: "erd",
				Length: 32,
			},
		},
		RabbitMQ: config.RabbitMQConfig{
			BlockDataExchange: config.RabbitMQExchangeConfig{Name: "block_data", Type: "fanout"},
		},
		BlockData: config.BlockDataConfig{
			Enabled:      true,
			Denomination: 18,
		},
	}
}

func TestCreateBlockDataPreparer(t *testing.T) {
	t.Parallel()

	t.Run("disabled, should return nil", func(t *testing.T) {
		cfg := createBlockDataConfig()
		cfg.BlockData.Enabled = false

		preparer, err := CreateBlockDataPreparer(common.MessageQueuePublisherType, cfg)
		require.Nil(t, err)
		require.True(t, check.IfNil(preparer))
	})
	t.Run("ws publisher type, should return nil", func(t *testing.T) {
		preparer, err := CreateBlockDataPreparer(common.WSPublisherType, createBlockDataConfig())
		require.Nil(t, err)
		require.True(t, check.IfNil(preparer))
	})
	t.Run("no block data exchange, should fail", func(t *testing.T) {
		cfg := createBlockDataConfig()
		cfg.RabbitMQ.BlockDataExchange.Name = ""

		preparer, err := CreateBlockDataPreparer(common.MessageQueuePublisherType, cfg)
		require.True(t, errors.Is(err, rabbitmq.ErrInvalidRabbitMqExchangeName))
		require.True(t, check.IfNil(preparer))
	})
	t.Run("should work", func(t *testing.T) {
		preparer, err := CreateBlockDataPreparer(common.MessageQueuePublisherType, createBlockDataConfig())
		require.Nil(t, err)
		require.False(t, check.IfNil(preparer))
	})
}
