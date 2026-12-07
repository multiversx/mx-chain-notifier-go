package factory

import (
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/config"
	"github.com/multiversx/mx-chain-notifier-go/disabled"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher/hub"
	"github.com/multiversx/mx-chain-notifier-go/filters"
)

// CreateHub creates a common hub component
func CreateHub(apiType string, wsSubscribersConfig config.WSSubscribersConfig) (dispatcher.Hub, error) {
	switch apiType {
	case common.MessageQueuePublisherType:
		return &disabled.Hub{}, nil
	case common.WSPublisherType:
		return createHub(wsSubscribersConfig)
	default:
		return nil, common.ErrInvalidAPIType
	}
}

func createHub(wsSubscribersConfig config.WSSubscribersConfig) (dispatcher.Hub, error) {
	args := hub.ArgsCommonHub{
		Filter:             filters.NewDefaultFilter(),
		SubscriptionMapper: dispatcher.NewSubscriptionMapper(wsSubscribersConfig.MaxSubscriptionsPerConnection),
	}
	return hub.NewCommonHub(args)
}
