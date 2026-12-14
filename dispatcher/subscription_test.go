package dispatcher

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/stretchr/testify/require"
)

func TestSubscriptionMap_Subscriptions(t *testing.T) {
	t.Parallel()

	subMap := NewSubscriptionMapper(0)

	subEvents := generateSubscribeEvents(10)

	for _, subEvent := range subEvents {
		subMap.MatchSubscribeEvent(subEvent)
	}

	subs := subMap.Subscriptions()

	require.NotEmpty(t, subs[common.PushLogsAndEvents])
}

func TestSubscriptionsMap_ShouldMatchAllForEmptySubscriptionEntry(t *testing.T) {
	t.Parallel()

	entry := data.SubscriptionEntry{}

	subMap := NewSubscriptionMapper(0)

	require.True(t, subMap.matchLevelFromInput(entry) == MatchAll)
}

func TestSubscriptionMapper_MatchSubscribeEventResultsInCorrectSet(t *testing.T) {
	t.Parallel()

	subEvents := generateSubscribeEvents(10)

	subMap := NewSubscriptionMapper(0)

	for _, subEvent := range subEvents {
		subMap.MatchSubscribeEvent(subEvent)
	}

	var subsFromEntries []data.Subscription
	matchAllAdded := make(map[uuid.UUID]bool)
	for _, subEvent := range subEvents {
		if len(subEvent.SubscriptionEntries) == 0 && !matchAllAdded[subEvent.DispatcherID] {
			// identical subscriptions of the same dispatcher are stored only once
			matchAllAdded[subEvent.DispatcherID] = true
			subsFromEntries = append(subsFromEntries, data.Subscription{
				DispatcherID: subEvent.DispatcherID,
				MatchLevel:   MatchAll,
				EventType:    common.PushLogsAndEvents,
			})
		}
		for _, entry := range subEvent.SubscriptionEntries {
			subsFromEntries = append(subsFromEntries, data.Subscription{
				Address:      entry.Address,
				Identifier:   entry.Identifier,
				Topics:       entry.Topics,
				DispatcherID: subEvent.DispatcherID,
				MatchLevel:   subMap.matchLevelFromInput(entry),
				EventType:    entry.EventType,
			})
		}
	}

	subsFromMap := subMap.Subscriptions()

	require.True(t, len(subsFromMap[common.PushLogsAndEvents]) == len(subsFromEntries))

	for _, subs := range subsFromMap {
		for _, sub1 := range subs {
			found := false
			for _, sub2 := range subsFromEntries {
				if reflect.DeepEqual(sub1, sub2) {
					found = true
				}
			}
			require.True(t, found)
		}
	}
}

func TestSubscriptionMap_MatchSubscribeEventCorrectMatchLevel(t *testing.T) {
	t.Parallel()

	addr1 := "erd111"
	addr2 := "erd222"
	addr3 := "erd333"
	dispatcherId := uuid.New()
	subEvent := data.SubscribeEvent{
		SubscriptionEntries: []data.SubscriptionEntry{
			{
				Address: addr1,
			},
			{
				Address:    addr2,
				Identifier: "ESDTTransfer",
			},
			{
				Identifier: "wrapEGLD",
			},
			{
				Address:    addr3,
				Identifier: "withdraw",
				Topics:     []string{"1", "2"},
			},
		},
		DispatcherID: dispatcherId,
	}

	subMap := NewSubscriptionMapper(0)
	require.Nil(t, subMap.MatchSubscribeEvent(subEvent))

	subs := subMap.Subscriptions()[common.PushLogsAndEvents]
	require.Len(t, subs, 4)
	require.Equal(t, MatchAddress, subs[0].MatchLevel)
	require.Equal(t, MatchAddressIdentifier, subs[1].MatchLevel)
	require.Equal(t, MatchIdentifier, subs[2].MatchLevel)
	require.Equal(t, MatchTopics, subs[3].MatchLevel)
}

func TestSubscriptionMapper_EquivalentSubscriptionsAreStoredOnce(t *testing.T) {
	t.Parallel()

	t.Run("fields ignored by the match level are ignored when deduplicating", func(t *testing.T) {
		t.Parallel()

		subMap := NewSubscriptionMapper(0)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID: uuid.New(),
			SubscriptionEntries: []data.SubscriptionEntry{
				// match all: an address without the erd tag and no identifier
				{Address: "junk1"},
				{Address: "junk2"},
				{},
				// match by identifier: the address is not used
				{Address: "junk3", Identifier: "id"},
				{Identifier: "id"},
				// match by address: topics are only used together with an identifier
				{Address: "erd1", Topics: []string{"t1"}},
				{Address: "erd1"},
			},
		})
		require.Nil(t, err)

		subs := subMap.Subscriptions()[common.PushLogsAndEvents]
		require.Len(t, subs, 3)
		require.Equal(t, MatchAll, subs[0].MatchLevel)
		require.Equal(t, MatchIdentifier, subs[1].MatchLevel)
		require.Equal(t, MatchAddress, subs[2].MatchLevel)
	})

	t.Run("event types other than all_events are stored once per event type", func(t *testing.T) {
		t.Parallel()

		dispatcherID := uuid.New()
		subMap := NewSubscriptionMapper(0)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID: dispatcherID,
			SubscriptionEntries: []data.SubscriptionEntry{
				{EventType: common.BlockEvents, Address: "erd1"},
				{EventType: common.BlockEvents, Identifier: "id"},
				{EventType: common.BlockTxs},
			},
		})
		require.Nil(t, err)
		err = subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID:        dispatcherID,
			SubscriptionEntries: []data.SubscriptionEntry{{EventType: common.BlockTxs, Address: "erd2"}},
		})
		require.Nil(t, err)

		subs := subMap.Subscriptions()
		require.Len(t, subs[common.BlockEvents], 1)
		require.Len(t, subs[common.BlockTxs], 1)
	})

	t.Run("topics are compared as a list", func(t *testing.T) {
		t.Parallel()

		subMap := NewSubscriptionMapper(0)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID: uuid.New(),
			SubscriptionEntries: []data.SubscriptionEntry{
				{Address: "erd1", Identifier: "id", Topics: []string{"ab", "c"}},
				{Address: "erd1", Identifier: "id", Topics: []string{"a", "bc"}},
				{Address: "erd1", Identifier: "id", Topics: []string{"a", "bc"}},
			},
		})
		require.Nil(t, err)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], 2)
	})
}

func TestSubscriptionMapper_RemoveSubscriptions(t *testing.T) {
	t.Parallel()

	subEvents := generateSubscribeEvents(10)

	subMap := NewSubscriptionMapper(0)

	for _, subEvent := range subEvents {
		subMap.MatchSubscribeEvent(subEvent)
	}

	rmDispatcherID := subEvents[2].DispatcherID

	subMap.RemoveSubscriptions(rmDispatcherID)

	subsFromMap := subMap.Subscriptions()

	for _, subs := range subsFromMap {
		for _, sub := range subs {
			if sub.DispatcherID == rmDispatcherID {
				t.Error("should clear all subscriptions")
			}
		}
	}
}

func TestSubscriptionMapper_IdenticalSubscriptionsAreStoredOnce(t *testing.T) {
	t.Parallel()

	dispatcherID := uuid.New()
	entry := data.SubscriptionEntry{Address: "erd1", Identifier: "id", Topics: []string{"t"}}
	subMap := NewSubscriptionMapper(0)

	subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID})
	subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID})
	subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: []data.SubscriptionEntry{entry, entry, {}}})
	subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: []data.SubscriptionEntry{entry}})

	// the empty entry is the same match-all subscription as the empty subscribe event
	require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], 2)
}

func TestSubscriptionMapper_SubscriptionsPerDispatcherAreBounded(t *testing.T) {
	t.Parallel()

	newEntries := func(start, num int) []data.SubscriptionEntry {
		entries := make([]data.SubscriptionEntry, 0, num)
		for i := start; i < start+num; i++ {
			entries = append(entries, data.SubscriptionEntry{Identifier: fmt.Sprintf("id%d", i)})
		}
		return entries
	}

	t.Run("oversized subscribe event is rejected", func(t *testing.T) {
		t.Parallel()

		subMap := NewSubscriptionMapper(0)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID:        uuid.New(),
			SubscriptionEntries: newEntries(0, DefaultMaxSubscriptionsPerDispatcher+1),
		})
		require.ErrorIs(t, err, ErrTooManySubscriptions)
		require.Empty(t, subMap.Subscriptions())
	})

	t.Run("duplicate entries in one event do not count against the limit", func(t *testing.T) {
		t.Parallel()

		entries := newEntries(0, DefaultMaxSubscriptionsPerDispatcher)
		entries = append(entries, entries...)

		subMap := NewSubscriptionMapper(0)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: uuid.New(), SubscriptionEntries: entries})
		require.Nil(t, err)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], DefaultMaxSubscriptionsPerDispatcher)
	})

	t.Run("limit is enforced across subscribe events", func(t *testing.T) {
		t.Parallel()

		dispatcherID := uuid.New()
		otherDispatcherID := uuid.New()
		subMap := NewSubscriptionMapper(0)

		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: newEntries(0, DefaultMaxSubscriptionsPerDispatcher-1)})
		require.Nil(t, err)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], DefaultMaxSubscriptionsPerDispatcher-1)

		// would exceed the limit: nothing from this event is stored
		err = subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: newEntries(1000, 2)})
		require.ErrorIs(t, err, ErrTooManySubscriptions)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], DefaultMaxSubscriptionsPerDispatcher-1)

		for i := 0; i < 10; i++ {
			_ = subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: newEntries(2000+i, 1)})
		}
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], DefaultMaxSubscriptionsPerDispatcher)

		// re-sending a subscription the dispatcher already holds is accepted
		err = subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: dispatcherID, SubscriptionEntries: newEntries(0, 1)})
		require.Nil(t, err)

		// the limit is per dispatcher
		err = subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: otherDispatcherID})
		require.Nil(t, err)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], DefaultMaxSubscriptionsPerDispatcher+1)
	})

	t.Run("configured limit is used", func(t *testing.T) {
		t.Parallel()

		subMap := NewSubscriptionMapper(3)
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: uuid.New(), SubscriptionEntries: newEntries(0, 4)})
		require.ErrorIs(t, err, ErrTooManySubscriptions)

		err = subMap.MatchSubscribeEvent(data.SubscribeEvent{DispatcherID: uuid.New(), SubscriptionEntries: newEntries(0, 3)})
		require.Nil(t, err)
		require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], 3)
	})
}

func TestSubscriptionMapper_OversizedEntryIsRejected(t *testing.T) {
	t.Parallel()

	subMap := NewSubscriptionMapper(0)
	dispatcherID := uuid.New()

	err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
		DispatcherID: dispatcherID,
		SubscriptionEntries: []data.SubscriptionEntry{
			{Identifier: "id"},
			{Address: "erd1", Identifier: "id", Topics: []string{strings.Repeat("a", MaxSubscriptionEntrySize)}},
		},
	})
	require.ErrorIs(t, err, ErrSubscriptionEntryTooLarge)
	require.Empty(t, subMap.Subscriptions())

	err = subMap.MatchSubscribeEvent(data.SubscribeEvent{
		DispatcherID:        dispatcherID,
		SubscriptionEntries: []data.SubscriptionEntry{{Identifier: strings.Repeat("a", MaxSubscriptionEntrySize)}},
	})
	require.Nil(t, err)
}

func generateSubscribeEvents(num int) []data.SubscribeEvent {
	var randSeed = rand.New(rand.NewSource(time.Now().UnixNano()))

	idsLen := num / 4
	var dispatcherIDs []uuid.UUID
	for i := 0; i < idsLen; i++ {
		dispatcherIDs = append(dispatcherIDs, uuid.New())
	}

	var events []data.SubscribeEvent
	for i := 0; i < num; i++ {
		dispatchID := dispatcherIDs[randSeed.Intn(idsLen)]
		numEntries := randSeed.Intn(3)

		var subEntries []data.SubscriptionEntry
		if numEntries > 0 {
			for entryIdx := 0; entryIdx < numEntries; entryIdx++ {
				var topics []string
				if randSeed.Intn(2) == 1 {
					topics = []string{randStr(12), randStr(60)}
				}

				entry := data.SubscriptionEntry{
					Address:    fmt.Sprintf("erd%s", randStr(30)),
					Identifier: randStr(12),
					Topics:     topics,
					EventType:  common.PushLogsAndEvents,
				}
				subEntries = append(subEntries, entry)
			}
		}
		event := data.SubscribeEvent{
			DispatcherID:        dispatchID,
			SubscriptionEntries: subEntries,
		}
		events = append(events, event)
	}
	return events
}

func randStr(length int) string {
	randSeed := rand.New(rand.NewSource(time.Now().UnixNano()))
	charset := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, length)
	for i := range b {
		b[i] = charset[randSeed.Intn(len(charset))]
	}
	return string(b)
}

func TestSubscriptionMapper_TooManyTopicsAreRejected(t *testing.T) {
	t.Parallel()

	subMap := NewSubscriptionMapper(0)
	dispatcherID := uuid.New()

	// empty topics add nothing to the entry size, so only the topics limit stops them
	err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
		DispatcherID: dispatcherID,
		SubscriptionEntries: []data.SubscriptionEntry{
			{Address: "erd1", Identifier: "id", Topics: make([]string, MaxTopicsPerSubscriptionEntry+1)},
		},
	})
	require.ErrorIs(t, err, ErrSubscriptionEntryTooLarge)
	require.Empty(t, subMap.Subscriptions())

	err = subMap.MatchSubscribeEvent(data.SubscribeEvent{
		DispatcherID: dispatcherID,
		SubscriptionEntries: []data.SubscriptionEntry{
			{Address: "erd1", Identifier: "id", Topics: make([]string, MaxTopicsPerSubscriptionEntry)},
		},
	})
	require.Nil(t, err)
	require.Len(t, subMap.Subscriptions()[common.PushLogsAndEvents], 1)
}

func TestSubscriptionMapper_TopicsAreStoredOnlyForTopicsMatchLevel(t *testing.T) {
	t.Parallel()

	subMap := NewSubscriptionMapper(0)
	dispatcherID := uuid.New()

	err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
		DispatcherID: dispatcherID,
		SubscriptionEntries: []data.SubscriptionEntry{
			{Identifier: "id", Topics: []string{"t1", "t2"}},
			{Address: "erd1", Identifier: "id", Topics: []string{"t1", "t2"}},
		},
	})
	require.Nil(t, err)

	subs := subMap.Subscriptions()[common.PushLogsAndEvents]
	require.Len(t, subs, 2)
	for _, sub := range subs {
		switch sub.MatchLevel {
		case MatchIdentifier:
			require.Nil(t, sub.Topics)
		case MatchTopics:
			require.Equal(t, []string{"t1", "t2"}, sub.Topics)
		default:
			require.Fail(t, "unexpected match level", sub.MatchLevel)
		}
	}
}

func TestSubscriptionMapper_StoredKeysMatchStoredSubscriptions(t *testing.T) {
	t.Parallel()

	subMap := NewSubscriptionMapper(0)
	dispatcherID := uuid.New()

	for i := 0; i < 3; i++ {
		err := subMap.MatchSubscribeEvent(data.SubscribeEvent{
			DispatcherID: dispatcherID,
			SubscriptionEntries: []data.SubscriptionEntry{
				{Identifier: fmt.Sprintf("id%d", i)},
				{Identifier: "shared"},
			},
		})
		require.Nil(t, err)
	}

	subMap.rwMut.RLock()
	defer subMap.rwMut.RUnlock()

	stored := subMap.subscriptions[dispatcherID]
	require.Len(t, stored.subscriptions, 4)
	require.Len(t, stored.keys, 4)
	for _, sub := range stored.subscriptions {
		_, ok := stored.keys[subscriptionKey(sub)]
		require.True(t, ok)
	}
}
