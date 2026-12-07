package dispatcher

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/google/uuid"
	logger "github.com/multiversx/mx-chain-logger-go"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
)

var log = logger.GetOrCreate("subscription")

const (
	// MatchAll signals that all events will be matched
	MatchAll = "*"

	// MatchAddress signals that events will be filtered by (address)
	MatchAddress = "match:address"

	// MatchAddressIdentifier signals that events will be filtered by (address,identifier)
	MatchAddressIdentifier = "match:addressIdentifier"

	// MatchIdentifier signals that events will be filtered by (identifier)
	MatchIdentifier = "match:identifier"

	// MatchTopics signals that events will be filtered by (address,identifier,[topics_pattern])
	MatchTopics = "match:topics"
)

const (
	erdTag = "erd"

	// DefaultMaxSubscriptionsPerDispatcher is the number of distinct subscriptions a single dispatcher can hold
	// when no other value is configured
	DefaultMaxSubscriptionsPerDispatcher = 100

	// MaxSubscriptionEntrySize is the maximum size, in bytes, of the address, identifier, event type and topics
	// of a single subscription entry, added together
	MaxSubscriptionEntrySize = 1024
)

// SubscriptionMapper defines a subscriptions manager component
type SubscriptionMapper struct {
	rwMut                         sync.RWMutex
	subscriptions                 map[uuid.UUID][]data.Subscription
	maxSubscriptionsPerDispatcher int
}

// NewSubscriptionMapper initializes an empty map for subscriptions. A dispatcher can hold at most
// maxSubscriptionsPerDispatcher distinct subscriptions; 0 selects DefaultMaxSubscriptionsPerDispatcher
func NewSubscriptionMapper(maxSubscriptionsPerDispatcher uint32) *SubscriptionMapper {
	maxSubscriptions := int(maxSubscriptionsPerDispatcher)
	if maxSubscriptions == 0 {
		maxSubscriptions = DefaultMaxSubscriptionsPerDispatcher
	}

	return &SubscriptionMapper{
		rwMut:                         sync.RWMutex{},
		subscriptions:                 make(map[uuid.UUID][]data.Subscription),
		maxSubscriptionsPerDispatcher: maxSubscriptions,
	}
}

// MatchSubscribeEvent creates a subscription entry in the subscriptions map
// It assigns each SubscribeEvent a match level from the input provided
// Equivalent subscriptions are stored only once. A subscribe event that has an oversized entry, or that would make
// the dispatcher exceed its subscriptions limit, is rejected entirely and an error is returned
func (sm *SubscriptionMapper) MatchSubscribeEvent(event data.SubscribeEvent) error {
	newSubscriptions, err := sm.subscriptionsFromEvent(event)
	if err != nil {
		log.Warn("rejected subscribe event", "dispatcherID", event.DispatcherID, "error", err.Error())
		return err
	}

	numSubscriptions, err := sm.addSubscriptions(event.DispatcherID, newSubscriptions)
	if err != nil {
		log.Warn("rejected subscribe event", "dispatcherID", event.DispatcherID, "error", err.Error())
		return err
	}

	log.Info("subscribed dispatcher",
		"dispatcherID", event.DispatcherID,
		"num subscriptions", numSubscriptions,
	)

	return nil
}

func (sm *SubscriptionMapper) subscriptionsFromEvent(event data.SubscribeEvent) ([]data.Subscription, error) {
	if len(event.SubscriptionEntries) == 0 {
		return []data.Subscription{{
			DispatcherID: event.DispatcherID,
			MatchLevel:   MatchAll,
			EventType:    common.PushLogsAndEvents,
		}}, nil
	}

	newSubscriptions := make([]data.Subscription, 0, len(event.SubscriptionEntries))
	seen := make(map[string]struct{}, len(event.SubscriptionEntries))
	for i, subEntry := range event.SubscriptionEntries {
		entrySize := subscriptionEntrySize(subEntry)
		if entrySize > MaxSubscriptionEntrySize {
			return nil, fmt.Errorf("%w: entry %d has %d bytes, max %d bytes",
				ErrSubscriptionEntryTooLarge, i, entrySize, MaxSubscriptionEntrySize)
		}

		sub := data.Subscription{
			Address:      subEntry.Address,
			Identifier:   subEntry.Identifier,
			Topics:       subEntry.Topics,
			DispatcherID: event.DispatcherID,
			MatchLevel:   sm.matchLevelFromInput(subEntry),
			EventType:    getEventType(subEntry),
		}

		key := subscriptionKey(sub)
		if _, duplicate := seen[key]; duplicate {
			continue
		}
		seen[key] = struct{}{}
		newSubscriptions = append(newSubscriptions, sub)

		// distinct subscriptions in this event alone are already over the limit
		if len(newSubscriptions) > sm.maxSubscriptionsPerDispatcher {
			return nil, fmt.Errorf("%w: more than %d distinct subscriptions in one subscribe event",
				ErrTooManySubscriptions, sm.maxSubscriptionsPerDispatcher)
		}
	}

	return newSubscriptions, nil
}

// addSubscriptions stores the subscriptions not already held by the dispatcher and returns how many it holds.
// It does not log, so the lock that Publish needs is never held while writing logs
func (sm *SubscriptionMapper) addSubscriptions(dispatcherID uuid.UUID, newSubscriptions []data.Subscription) (int, error) {
	sm.rwMut.Lock()
	defer sm.rwMut.Unlock()

	existing := sm.subscriptions[dispatcherID]
	existingKeys := make(map[string]struct{}, len(existing))
	for _, sub := range existing {
		existingKeys[subscriptionKey(sub)] = struct{}{}
	}

	toAdd := make([]data.Subscription, 0, len(newSubscriptions))
	for _, sub := range newSubscriptions {
		if _, duplicate := existingKeys[subscriptionKey(sub)]; duplicate {
			continue
		}
		toAdd = append(toAdd, sub)
	}

	numSubscriptions := len(existing) + len(toAdd)
	if numSubscriptions > sm.maxSubscriptionsPerDispatcher {
		return len(existing), fmt.Errorf("%w: the dispatcher would hold %d subscriptions, max %d",
			ErrTooManySubscriptions, numSubscriptions, sm.maxSubscriptionsPerDispatcher)
	}

	sm.subscriptions[dispatcherID] = append(existing, toAdd...)

	return numSubscriptions, nil
}

func subscriptionEntrySize(subEntry data.SubscriptionEntry) int {
	size := len(subEntry.Address) + len(subEntry.Identifier) + len(subEntry.EventType)
	for _, topic := range subEntry.Topics {
		size += len(topic)
	}

	return size
}

// subscriptionKey identifies a subscription by the fields that decide what it receives, so that
// subscriptions which receive the same events are stored, and counted against the limit, only once.
// Only push events (all_events) are filtered by match level; any subscription to another event type
// receives every event of that type
func subscriptionKey(sub data.Subscription) string {
	if sub.EventType != common.PushLogsAndEvents {
		return sub.EventType
	}

	parts := []string{sub.EventType, sub.MatchLevel}
	switch sub.MatchLevel {
	case MatchAddress:
		parts = append(parts, sub.Address)
	case MatchIdentifier:
		parts = append(parts, sub.Identifier)
	case MatchAddressIdentifier:
		parts = append(parts, sub.Address, sub.Identifier)
	case MatchTopics:
		parts = append(parts, sub.Address, sub.Identifier)
		parts = append(parts, sub.Topics...)
	}

	// each part is length-prefixed, so two different lists of parts never give the same key
	var sb strings.Builder
	for _, part := range parts {
		sb.WriteString(strconv.Itoa(len(part)))
		sb.WriteByte(':')
		sb.WriteString(part)
	}

	return sb.String()
}

// RemoveSubscriptions removes all subscriptions registered by a dispatcher
func (sm *SubscriptionMapper) RemoveSubscriptions(dispatcherID uuid.UUID) {
	sm.rwMut.Lock()
	delete(sm.subscriptions, dispatcherID)
	sm.rwMut.Unlock()

	log.Debug("unsubscribed dispatcher", "dispatcherID", dispatcherID)
}

// Subscriptions returns a slice reflecting the subscriptions present in the map
func (sm *SubscriptionMapper) Subscriptions() map[string][]data.Subscription {
	sm.rwMut.RLock()
	defer sm.rwMut.RUnlock()

	subscriptions := make(map[string][]data.Subscription)
	for _, sub := range sm.subscriptions {
		for _, s := range sub {
			subscriptions[s.EventType] = append(subscriptions[s.EventType], s)
		}
	}

	return subscriptions
}

func (sm *SubscriptionMapper) matchLevelFromInput(subEntry data.SubscriptionEntry) string {
	hasAddress := subEntry.Address != "" && strings.Contains(subEntry.Address, erdTag)
	hasIdentifier := subEntry.Identifier != ""
	hasTopics := len(subEntry.Topics) > 0

	if hasAddress && hasIdentifier && hasTopics {
		return MatchTopics
	}
	if hasAddress && hasIdentifier {
		return MatchAddressIdentifier
	}
	if hasIdentifier {
		return MatchIdentifier
	}
	if hasAddress {
		return MatchAddress
	}

	return MatchAll
}

func getEventType(subEntry data.SubscriptionEntry) string {
	if subEntry.EventType == common.FinalizedBlockEvents ||
		subEntry.EventType == common.RevertBlockEvents ||
		subEntry.EventType == common.BlockTxs ||
		subEntry.EventType == common.BlockScrs ||
		subEntry.EventType == common.BlockEvents ||
		subEntry.EventType == common.BlockStateAccesses {
		return subEntry.EventType
	}

	return common.PushLogsAndEvents
}

// IsInterfaceNil returns true if there is no value under the interface
func (sm *SubscriptionMapper) IsInterfaceNil() bool {
	return sm == nil
}
