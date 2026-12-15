package hub

import (
	"sync"

	"github.com/google/uuid"
	"github.com/multiversx/mx-chain-core-go/core/check"
	logger "github.com/multiversx/mx-chain-logger-go"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/dispatcher"
	"github.com/multiversx/mx-chain-notifier-go/filters"
)

var log = logger.GetOrCreate("hub")

// ArgsCommonHub defines the arguments needed for common hub creation
type ArgsCommonHub struct {
	Filter             filters.EventFilter
	SubscriptionMapper dispatcher.SubscriptionMapperHandler
}

type commonHub struct {
	filter             filters.EventFilter
	subscriptionMapper dispatcher.SubscriptionMapperHandler
	mutDispatchers     sync.RWMutex
	dispatchers        map[uuid.UUID]dispatcher.EventDispatcher
}

// NewCommonHub creates a new commonHub instance
func NewCommonHub(args ArgsCommonHub) (*commonHub, error) {
	err := checkArgs(args)
	if err != nil {
		return nil, err
	}

	return &commonHub{
		mutDispatchers:     sync.RWMutex{},
		filter:             args.Filter,
		subscriptionMapper: args.SubscriptionMapper,
		dispatchers:        make(map[uuid.UUID]dispatcher.EventDispatcher),
	}, nil
}

func checkArgs(args ArgsCommonHub) error {
	if check.IfNil(args.Filter) {
		return ErrNilEventFilter
	}
	if check.IfNil(args.SubscriptionMapper) {
		return ErrNilSubscriptionMapper
	}

	return nil
}

// Subscribe is used by a dispatcher to send a dispatcher.SubscribeEvent
// It returns an error if the subscribe event was rejected
func (ch *commonHub) Subscribe(event data.SubscribeEvent) error {
	return ch.subscriptionMapper.MatchSubscribeEvent(event)
}

// RegisterEvent will send event to a receive-only channel used to register dispatchers
func (ch *commonHub) RegisterEvent(event dispatcher.EventDispatcher) {
	ch.registerDispatcher(event)
}

// UnregisterEvent will send event to a receive-only channel used by a dispatcher to signal it has disconnected
func (ch *commonHub) UnregisterEvent(event dispatcher.EventDispatcher) {
	ch.unregisterDispatcher(event)
}

// pushTarget is a dispatcher with the events that match its subscriptions
type pushTarget struct {
	d      dispatcher.EventDispatcher
	events []data.Event
}

// Publish sends each dispatcher a single message with the events that match its subscriptions. All the
// messages are built before any is sent, so that if one of them cannot be built, for example because it is
// too large, no dispatcher receives the block and the error is returned, so that the block is sent again
func (ch *commonHub) Publish(blockEvents data.BlockEvents) error {
	targets, messages, err := ch.preparePushMessages(blockEvents)
	if err != nil {
		return err
	}

	for i, t := range targets {
		t.d.SendPushEvents(messages[i])
	}

	return nil
}

// preparePushMessages builds the message of every dispatcher subscribed to the events of the block, without
// sending any. It returns the first error, for example a message that is too large
func (ch *commonHub) preparePushMessages(blockEvents data.BlockEvents) ([]pushTarget, [][]byte, error) {
	targets := ch.pushTargets(blockEvents)

	// messages are built and delivered outside the lock so a slow or stuck subscriber
	// can never block registration/unregistration of other dispatchers
	messages := make([][]byte, 0, len(targets))
	for _, t := range targets {
		message, err := t.d.PreparePushEvents(t.events)
		if err != nil {
			return nil, nil, err
		}
		messages = append(messages, message)
	}

	return targets, messages, nil
}

// pushTargets returns the dispatchers subscribed to events, each with the events of the block that match its
// subscriptions
func (ch *commonHub) pushTargets(blockEvents data.BlockEvents) []pushTarget {
	subscriptions := ch.subscriptionMapper.Subscriptions()[common.PushLogsAndEvents]
	if len(subscriptions) == 0 {
		return nil
	}

	// group subscriptions by dispatcher so that each dispatcher gets a single
	// push per block, regardless of how many subscriptions it registered
	subsByDispatcher := make(map[uuid.UUID][]data.Subscription)
	for _, sub := range subscriptions {
		subsByDispatcher[sub.DispatcherID] = append(subsByDispatcher[sub.DispatcherID], sub)
	}

	ch.mutDispatchers.RLock()
	defer ch.mutDispatchers.RUnlock()

	targets := make([]pushTarget, 0, len(subsByDispatcher))
	for dispatcherID, subs := range subsByDispatcher {
		d, ok := ch.dispatchers[dispatcherID]
		if !ok {
			continue
		}

		events := make([]data.Event, 0)
		for _, event := range blockEvents.Events {
			if ch.matchAnySubscription(subs, event) {
				events = append(events, event)
			}
		}
		targets = append(targets, pushTarget{d: d, events: events})
	}

	return targets
}

func (ch *commonHub) matchAnySubscription(subs []data.Subscription, event data.Event) bool {
	for _, sub := range subs {
		if ch.filter.MatchEvent(sub, event) {
			return true
		}
	}

	return false
}

// targetDispatchers returns the (deduplicated) live dispatchers currently
// subscribed to eventType. The hub lock is held only while reading the
// dispatchers map, never while delivering events to them.
func (ch *commonHub) targetDispatchers(eventType string) []dispatcher.EventDispatcher {
	subs := ch.subscriptionMapper.Subscriptions()[eventType]
	if len(subs) == 0 {
		return nil
	}

	ch.mutDispatchers.RLock()
	defer ch.mutDispatchers.RUnlock()

	seen := make(map[uuid.UUID]struct{}, len(subs))
	targets := make([]dispatcher.EventDispatcher, 0, len(subs))
	for _, sub := range subs {
		if _, duplicate := seen[sub.DispatcherID]; duplicate {
			continue
		}
		seen[sub.DispatcherID] = struct{}{}

		if d, ok := ch.dispatchers[sub.DispatcherID]; ok {
			targets = append(targets, d)
		}
	}

	return targets
}

// PublishRevert will publish revert event to dispatcher
func (ch *commonHub) PublishRevert(revertBlock data.RevertBlock) error {
	for _, d := range ch.targetDispatchers(common.RevertBlockEvents) {
		d.RevertEvent(revertBlock)
	}

	return nil
}

// PublishFinalized will publish finalized event to dispatcher
func (ch *commonHub) PublishFinalized(finalizedBlock data.FinalizedBlock) error {
	for _, d := range ch.targetDispatchers(common.FinalizedBlockEvents) {
		d.FinalizedEvent(finalizedBlock)
	}

	return nil
}

// PublishTxs will publish txs event to dispatcher
func (ch *commonHub) PublishTxs(blockTxs data.BlockTxs) error {
	for _, d := range ch.targetDispatchers(common.BlockTxs) {
		d.TxsEvent(blockTxs)
	}

	return nil
}

// PublishBlockEventsWithOrder will publish block events with order to dispatcher
func (ch *commonHub) PublishBlockEventsWithOrder(blockTxs data.BlockEventsWithOrder) error {
	for _, d := range ch.targetDispatchers(common.BlockEvents) {
		d.BlockEvents(blockTxs)
	}

	return nil
}

// PublishScrs will publish scrs events to dispatcher
func (ch *commonHub) PublishScrs(blockScrs data.BlockScrs) error {
	for _, d := range ch.targetDispatchers(common.BlockScrs) {
		d.ScrsEvent(blockScrs)
	}

	return nil
}

// PublishStateAccesses will publish state accesses to dispatcher
func (ch *commonHub) PublishStateAccesses(stateAccesses data.BlockStateAccesses) error {
	for _, d := range ch.targetDispatchers(common.BlockStateAccesses) {
		d.StateAccessesEvent(stateAccesses)
	}

	return nil
}

// PublishBlockData does nothing, the block data is published only to rabbitMQ
func (ch *commonHub) PublishBlockData(_ data.BlockData) error {
	return nil
}

// CheckSaveBlockMessages builds the events message of every subscribed dispatcher, without sending any, and
// returns an error if one of them cannot be built, for example because it is too large. It lets the caller check
// every execution result of a delivery before publishing the first one, so that during a stall the results before
// the failing one are not sent again on every retry. Only the events message has a size limit.
func (ch *commonHub) CheckSaveBlockMessages(messages data.SaveBlockMessages) error {
	_, _, err := ch.preparePushMessages(messages.Events)
	return err
}

// registerDispatcher and unregisterDispatcher log after releasing the hub lock, which Publish also takes,
// so that a slow log sink cannot stall delivery to every subscriber
func (ch *commonHub) registerDispatcher(d dispatcher.EventDispatcher) {
	ch.mutDispatchers.Lock()
	_, alreadyRegistered := ch.dispatchers[d.GetID()]
	if !alreadyRegistered {
		ch.dispatchers[d.GetID()] = d
	}
	ch.mutDispatchers.Unlock()

	if alreadyRegistered {
		return
	}

	log.Info("registered new dispatcher", "dispatcherID", d.GetID())
}

func (ch *commonHub) unregisterDispatcher(d dispatcher.EventDispatcher) {
	ch.mutDispatchers.Lock()
	delete(ch.dispatchers, d.GetID())
	ch.mutDispatchers.Unlock()

	ch.subscriptionMapper.RemoveSubscriptions(d.GetID())

	log.Info("unregistered dispatcher", "dispatcherID", d.GetID())
}

// Close will close the goroutine and channels
func (ch *commonHub) Close() error {
	return nil
}

// IsInterfaceNil returns true if there is no value under the interface
func (ch *commonHub) IsInterfaceNil() bool {
	return ch == nil
}
