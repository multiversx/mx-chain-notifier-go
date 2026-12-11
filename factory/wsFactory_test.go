package factory

import (
	"testing"

	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/disabled"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/stretchr/testify/require"
)

func TestCreateWSObserverConnector(t *testing.T) {
	t.Parallel()

	t.Run("disabled connector does not check the config", func(t *testing.T) {
		t.Parallel()

		connector, err := CreateWSObserverConnector(config.WebSocketConfig{Enabled: false}, &mocks.FacadeStub{}, 0)
		require.Nil(t, err)
		require.IsType(t, &disabled.WSHandler{}, connector)
	})

	t.Run("enabled connector that acknowledges failed payloads should error", func(t *testing.T) {
		t.Parallel()

		cfg := config.WebSocketConfig{
			Enabled:            true,
			URL:                "localhost:0",
			Mode:               "server",
			BlockingAckOnError: false,
			DataMarshallerType: "json",
		}
		connector, err := CreateWSObserverConnector(cfg, &mocks.FacadeStub{}, 0)
		require.ErrorIs(t, err, common.ErrNonBlockingAckOnError)
		require.Nil(t, connector)
	})
}

func TestCheckWSObsConnectorConfig(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, checkWSObsConnectorConfig(config.WebSocketConfig{BlockingAckOnError: false}), common.ErrNonBlockingAckOnError)
	require.Nil(t, checkWSObsConnectorConfig(config.WebSocketConfig{BlockingAckOnError: true, Mode: "server"}))
	require.Nil(t, checkWSObsConnectorConfig(config.WebSocketConfig{BlockingAckOnError: true, Mode: "client"}))
}
