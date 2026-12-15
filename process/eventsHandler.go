package process

import (
	"context"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/check"
	logger "github.com/multiversx/mx-chain-logger-go"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
)

var log = logger.GetOrCreate("process")

const (
	setRetryDuration       = time.Millisecond * 500
	reconnectRetryDuration = time.Second * 2
	minRetries             = 1
	revertKeyPrefix        = "revert_"
	finalizedKeyPrefix     = "finalized_"
	v3BatchLockPrefix      = "v3batchlock_"
	eventLockPrefix        = "eventlock_"

	rabbitmqMetricPrefix = "RabbitMQ"
	redisMetricPrefix    = "Redis"
)

// ArgsEventsHandler defines the arguments needed for an events handler
type ArgsEventsHandler struct {
	Locker               LockService
	Publisher            Publisher
	StatusMetricsHandler common.StatusMetricsHandler
	EventsInterceptor    EventsInterceptor
	CheckDuplicates      bool
	// BlockDataPreparer is optional: if it is nil, the block data is not published
	BlockDataPreparer BlockDataPreparer
}

type eventsHandler struct {
	locker            LockService
	publisher         Publisher
	metricsHandler    common.StatusMetricsHandler
	eventsInterceptor EventsInterceptor
	checkDuplicates   bool
	blockDataPreparer BlockDataPreparer
}

// NewEventsHandler creates a new events handler component
func NewEventsHandler(args ArgsEventsHandler) (*eventsHandler, error) {
	err := checkArgs(args)
	if err != nil {
		return nil, err
	}

	return &eventsHandler{
		locker:            args.Locker,
		publisher:         args.Publisher,
		metricsHandler:    args.StatusMetricsHandler,
		eventsInterceptor: args.EventsInterceptor,
		checkDuplicates:   args.CheckDuplicates,
		blockDataPreparer: args.BlockDataPreparer,
	}, nil
}

func checkArgs(args ArgsEventsHandler) error {
	if check.IfNil(args.Locker) {
		return ErrNilLockService
	}
	if check.IfNil(args.Publisher) {
		return ErrNilPublisherService
	}
	if check.IfNil(args.StatusMetricsHandler) {
		return common.ErrNilStatusMetricsHandler
	}
	if check.IfNil(args.EventsInterceptor) {
		return ErrNilEventsInterceptor
	}

	return nil
}

// HandleSaveBlockEvents will handle save block events received from observer
func (eh *eventsHandler) HandleSaveBlockEvents(allEvents data.ArgsSaveBlockData) error {
	if check.IfNil(allEvents.Header) {
		return ErrNilBlockHeader
	}

	// V3 headers are handled by handleSaveBlockEventsV3, which dedupes per
	// execution-block hash instead of the outer proposed-header hash
	if allEvents.Header.IsHeaderV3() {
		return eh.handleSaveBlockEventsV3(allEvents)
	}

	blockHash := hex.EncodeToString(allEvents.HeaderHash)
	return eh.processEventOnce(common.PushLogsAndEvents, blockHash, func() error {
		return eh.handleSaveBlockEventsLegacy(allEvents, blockHash)
	})
}

func (eh *eventsHandler) handleSaveBlockEventsLegacy(allEvents data.ArgsSaveBlockData, blockHash string) error {
	eventsData, err := eh.processBlockEventsLegacy(&allEvents, blockHash)
	if err != nil {
		return err
	}

	headerTimeStamp := eventsData.Header.GetTimeStamp()
	headerTimeStampMs := allEvents.HeaderTimeStampMs
	shardID := eventsData.Header.GetShardID()
	nonce := eventsData.Header.GetNonce()

	messages, err := createSaveBlockMessages(eventsData, headerTimeStamp, headerTimeStampMs, shardID, nonce)
	if err != nil {
		return err
	}
	messages.BlockData = eh.prepareBlockData(&allEvents)[blockHash]

	// check all the messages before publishing any of them, so that a message which cannot be
	// published (for example, one that is too large) does not leave the block partially published
	err = eh.publisher.CheckSaveBlockMessages(messages)
	if err != nil {
		return err
	}

	return eh.publishSaveBlockMessages(messages)
}

// prepareBlockData returns the block data of the executed blocks from the saved block, mapped by the hex encoded
// block hash, or nil if the block data is not published
func (eh *eventsHandler) prepareBlockData(allEvents *data.ArgsSaveBlockData) map[string]*data.BlockData {
	if check.IfNil(eh.blockDataPreparer) {
		return nil
	}

	return eh.blockDataPreparer.PrepareBlockData(allEvents)
}

// processBlockEventsLegacy releases the duplicates marker if the interceptor panics, since nothing was published
func (eh *eventsHandler) processBlockEventsLegacy(allEvents *data.ArgsSaveBlockData, blockHash string) (*data.InterceptorBlockData, error) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		if eh.checkDuplicates {
			errUnlock := eh.locker.Unlock(context.Background(), getPrefixLockerKey(common.PushLogsAndEvents)+blockHash)
			if errUnlock != nil {
				log.Error("failed to release duplicates marker", "error", errUnlock.Error(), "block hash", blockHash)
			}
		}
		panic(r)
	}()

	return eh.eventsInterceptor.ProcessBlockEvents(allEvents)
}

// createSaveBlockMessages builds the messages that are published for a saved block
func createSaveBlockMessages(
	eventsData *data.InterceptorBlockData,
	headerTimeStamp uint64,
	headerTimeStampMs uint64,
	shardID uint32,
	nonce uint64,
) (data.SaveBlockMessages, error) {
	if eventsData == nil {
		return data.SaveBlockMessages{}, ErrNilEventsInterceptor
	}
	if check.IfNil(eventsData.Header) {
		return data.SaveBlockMessages{}, ErrNilBlockHeader
	}

	return data.SaveBlockMessages{
		Events: data.BlockEvents{
			Hash:        eventsData.Hash,
			ShardID:     shardID,
			TimeStamp:   headerTimeStamp,
			TimeStampMs: headerTimeStampMs,
			Events:      eventsData.LogEvents,
		},
		Txs: data.BlockTxs{
			Hash: eventsData.Hash,
			Txs:  eventsData.Txs,
		},
		Scrs: data.BlockScrs{
			Hash: eventsData.Hash,
			Scrs: eventsData.Scrs,
		},
		EventsWithOrder: data.BlockEventsWithOrder{
			Hash:        eventsData.Hash,
			ShardID:     shardID,
			TimeStamp:   headerTimeStamp,
			TimeStampMs: headerTimeStampMs,
			Txs:         eventsData.TxsWithOrder,
			Scrs:        eventsData.ScrsWithOrder,
			Events:      eventsData.LogEvents,
		},
		StateAccesses: data.BlockStateAccesses{
			Hash:                     eventsData.Hash,
			ShardID:                  shardID,
			TimeStampMs:              headerTimeStampMs,
			Nonce:                    nonce,
			StateAccessesPerAccounts: eventsData.StateAccessesPerAccounts,
		},
	}, nil
}

// publishSaveBlockMessages publishes the messages of a saved block, which have already been checked
func (eh *eventsHandler) publishSaveBlockMessages(messages data.SaveBlockMessages) error {
	t := time.Now()

	err := eh.handlePushEvents(messages.Events)
	if err != nil {
		return err
	}

	err = eh.handleBlockTxs(messages.Txs)
	if err != nil {
		return err
	}

	err = eh.handleBlockScrs(messages.Scrs)
	if err != nil {
		return err
	}

	err = eh.handleBlockEventsWithOrder(messages.EventsWithOrder)
	if err != nil {
		return err
	}

	err = eh.handleStateAccesses(messages.StateAccesses)
	if err != nil {
		return err
	}

	err = eh.handleBlockData(messages.BlockData)
	if err != nil {
		return err
	}

	log.Info("processed block events",
		"block hash", messages.Events.Hash,
		"shard", messages.Events.ShardID,
		"nonce", messages.StateAccesses.Nonce,
		"num events", len(messages.Events.Events),
		"num txs", len(messages.Txs.Txs),
		"num scrs", len(messages.Scrs.Scrs),
		"num state accesses accounts", len(messages.StateAccesses.StateAccessesPerAccounts),
		"duration", time.Since(t),
	)

	return nil
}

func (eh *eventsHandler) handleSaveBlockEventsV3(allEvents data.ArgsSaveBlockData) error {
	if eh.checkDuplicates {
		lockKey := v3BatchLockPrefix + hex.EncodeToString(allEvents.HeaderHash)

		// temporary lock with defer for the execution results batch
		// this is needed to avoid concurrent triggers for partially processed batches
		acquired := eh.tryLockWithRetry(lockKey, "v3 batch lock")
		if !acquired {
			// the batch is being processed by another request, which might still fail: answer with an error,
			// so that the batch is sent again, and not skipped
			log.Debug("received v3 block events that are being processed by another request",
				"lock key", lockKey,
			)
			return fmt.Errorf("%w, v3 batch lock key %s", ErrEventInProgress, lockKey)
		}
		defer eh.unlockWithRetry(lockKey, "v3 batch lock")
	}

	executionResultsData, err := eh.eventsInterceptor.ProcessBlockEventsV3(&allEvents)
	if err != nil {
		return err
	}

	shardID := allEvents.Header.GetShardID()
	blocksData := eh.prepareBlockData(&allEvents)

	// build and check the messages of every execution result before publishing the first one, so that a result
	// which cannot be published (for example, one that is too large) does not leave the delivery partially
	// published, with the results before it published again on every retry
	resultsMessages := make([]data.SaveBlockMessages, 0, len(executionResultsData))
	for _, executionResultData := range executionResultsData {
		timeStampSec := common.ConvertTimeStampMsToSec(executionResultData.TimeStampMs) // this is used for backwards compatibility
		messages, errCreate := createSaveBlockMessages(
			executionResultData,
			timeStampSec,
			executionResultData.TimeStampMs,
			shardID,
			executionResultData.Nonce,
		)
		if errCreate != nil {
			return errCreate
		}
		messages.BlockData = blocksData[executionResultData.Hash]

		err = eh.publisher.CheckSaveBlockMessages(messages)
		if err != nil {
			return err
		}

		resultsMessages = append(resultsMessages, messages)
	}

	for i, executionResultData := range executionResultsData {
		messages := resultsMessages[i]
		err = eh.processEventOnce(common.PushLogsAndEvents, executionResultData.Hash, func() error {
			return eh.publishSaveBlockMessages(messages)
		})
		if err != nil {
			return err
		}
	}

	return nil
}

// HandlePushEvents will handle push events received from observer
func (eh *eventsHandler) handlePushEvents(events data.BlockEvents) error {
	if events.Hash == "" {
		log.Debug("received empty hash", "event", common.PushLogsAndEvents,
			"will process", false,
		)
		return common.ErrReceivedEmptyEvents
	}

	if len(events.Events) == 0 {
		events.Events = make([]data.Event, 0)
	}

	log.Debug("received", "event", common.PushLogsAndEvents,
		"block hash", events.Hash,
		"num events", len(events.Events),
	)

	t := time.Now()
	err := eh.publisher.Broadcast(events)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.PushLogsAndEvents), time.Since(t))
	return err
}

// HandleRevertEvents will handle revents events received from observer
func (eh *eventsHandler) HandleRevertEvents(revertBlock data.RevertBlock) error {
	if revertBlock.Hash == "" {
		log.Warn("received empty hash", "event", common.RevertBlockEvents,
			"will process", false,
		)
		return nil
	}

	return eh.processEventOnce(common.RevertBlockEvents, revertBlock.Hash, func() error {
		log.Info("received", "event", common.RevertBlockEvents,
			"block hash", revertBlock.Hash,
			"shard", revertBlock.ShardID,
			"nonce", revertBlock.Nonce,
		)

		t := time.Now()
		err := eh.publisher.BroadcastRevert(revertBlock)
		eh.metricsHandler.AddRequest(getRabbitOpID(common.RevertBlockEvents), time.Since(t))
		return err
	})
}

// HandleFinalizedEvents will handle finalized events received from observer
func (eh *eventsHandler) HandleFinalizedEvents(finalizedBlock data.FinalizedBlock) error {
	if finalizedBlock.Hash == "" {
		log.Warn("received empty hash", "event", common.FinalizedBlockEvents,
			"will process", false,
		)
		return nil
	}

	return eh.processEventOnce(common.FinalizedBlockEvents, finalizedBlock.Hash, func() error {
		log.Debug("received", "event", common.FinalizedBlockEvents,
			"block hash", finalizedBlock.Hash,
		)

		t := time.Now()
		err := eh.publisher.BroadcastFinalized(finalizedBlock)
		eh.metricsHandler.AddRequest(getRabbitOpID(common.FinalizedBlockEvents), time.Since(t))
		return err
	})
}

// handleBlockTxs will handle txs events received from observer
func (eh *eventsHandler) handleBlockTxs(blockTxs data.BlockTxs) error {
	log.Debug("received", "event", common.BlockTxs,
		"block hash", blockTxs.Hash,
		"num txs", len(blockTxs.Txs),
	)

	t := time.Now()
	err := eh.publisher.BroadcastTxs(blockTxs)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.BlockTxs), time.Since(t))
	return err
}

// handleBlockScrs will handle scrs events received from observer
func (eh *eventsHandler) handleBlockScrs(blockScrs data.BlockScrs) error {
	log.Debug("received", "event", common.BlockScrs,
		"block hash", blockScrs.Hash,
		"num scrs", len(blockScrs.Scrs),
	)

	t := time.Now()
	err := eh.publisher.BroadcastScrs(blockScrs)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.BlockScrs), time.Since(t))
	return err
}

// handleBlockEventsWithOrder will handle full block events received from observer
func (eh *eventsHandler) handleBlockEventsWithOrder(blockTxs data.BlockEventsWithOrder) error {
	log.Debug("received", "event", common.BlockEvents,
		"block hash", blockTxs.Hash,
	)

	t := time.Now()
	err := eh.publisher.BroadcastBlockEventsWithOrder(blockTxs)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.BlockEvents), time.Since(t))
	return err
}

func (eh *eventsHandler) handleStateAccesses(stateAccesses data.BlockStateAccesses) error {
	log.Debug("received state accesses",
		"block hash", stateAccesses.Hash,
		"nonce", stateAccesses.Nonce,
		"stateAccesesPerAccounts num", len(stateAccesses.StateAccessesPerAccounts),
	)

	t := time.Now()
	err := eh.publisher.BroadcastStateAccesses(stateAccesses)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.BlockStateAccesses), time.Since(t))
	return err
}

// handleBlockData publishes the block data, if it is set
func (eh *eventsHandler) handleBlockData(blockData *data.BlockData) error {
	if blockData == nil {
		return nil
	}

	log.Debug("received", "event", common.BlockData,
		"block hash", blockData.BlockHash,
	)

	t := time.Now()
	err := eh.publisher.BroadcastBlockData(*blockData)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.BlockData), time.Since(t))
	return err
}

// processEventOnce calls process, unless the event was already processed. With duplicates check enabled:
//   - the event lock is taken for the duration of the call. A request that cannot take it gets
//     ErrEventInProgress, because the request holding it might still fail: the event is then sent again,
//     and not skipped as a duplicate;
//   - the processed marker is set only after process succeeds, and it is never removed, so a request
//     that finds it can safely skip the event.
func (eh *eventsHandler) processEventOnce(id, blockHash string, process func() error) error {
	if !eh.checkDuplicates {
		return process()
	}

	key := getPrefixLockerKey(id) + blockHash
	lockKey := eventLockPrefix + key

	acquired := eh.tryLockWithRetry(lockKey, "event lock")
	if !acquired {
		log.Debug("received events that are being processed by another request", "event", id, "block hash", blockHash)
		return fmt.Errorf("%w, event %s, block hash %s", ErrEventInProgress, id, blockHash)
	}
	defer eh.unlockWithRetry(lockKey, "event lock")

	processed := eh.wasEventProcessedWithRetry(id, key)
	if processed {
		log.Debug("received duplicated events, skipping", "event", id, "block hash", blockHash)
		return nil
	}

	err := process()
	if err != nil {
		return err
	}

	eh.markEventProcessedWithRetry(key)

	return nil
}

func (eh *eventsHandler) wasEventProcessedWithRetry(id, key string) bool {
	for {
		t := time.Now()
		processed, err := eh.locker.WasEventProcessed(context.Background(), key)
		eh.metricsHandler.AddRequest(getRedisOpID(id), time.Since(t))
		if err == nil {
			return processed
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to check event in locker", "key", key, "error", err.Error(), "has connection", hasConnection)
		waitBeforeLockerRetry(hasConnection)
	}
}

// markEventProcessedWithRetry retries until the processed marker is set. Giving up would make a retry
// of the event publish it again. While this loop runs, the event lock is held, so retries get an error.
func (eh *eventsHandler) markEventProcessedWithRetry(key string) {
	for {
		err := eh.locker.MarkEventProcessed(context.Background(), key)
		if err == nil {
			return
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to set processed marker, will retry", "key", key, "error", err.Error(), "has connection", hasConnection)
		waitBeforeLockerRetry(hasConnection)
	}
}

func (eh *eventsHandler) tryLockWithRetry(key string, description string) bool {
	for {
		acquired, err := eh.locker.TryLock(context.Background(), key)
		if err == nil {
			return acquired
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to acquire "+description, "key", key, "error", err.Error(), "has connection", hasConnection)
		waitBeforeLockerRetry(hasConnection)
	}
}

// unlockWithRetry deletes the provided lock from the locker, retrying until it succeeds. Giving up
// would leave the lock behind, and the retries of the event would be answered with an error until it
// expires. While this loop runs, the retries are answered with an error, so the event is not skipped.
func (eh *eventsHandler) unlockWithRetry(key string, description string) {
	for {
		err := eh.locker.Unlock(context.Background(), key)
		if err == nil {
			return
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to release "+description+", will retry",
			"key", key,
			"error", err.Error(),
			"has connection", hasConnection,
		)
		waitBeforeLockerRetry(hasConnection)
	}
}

func waitBeforeLockerRetry(hasConnection bool) {
	if !hasConnection {
		time.Sleep(reconnectRetryDuration)
		return
	}

	time.Sleep(setRetryDuration)
}

func getPrefixLockerKey(id string) string {
	// keep this matching for backwards compatibility
	switch id {
	case common.PushLogsAndEvents:
		return ""
	case common.RevertBlockEvents:
		return revertKeyPrefix
	case common.FinalizedBlockEvents:
		return finalizedKeyPrefix
	}

	return ""
}

func getRabbitOpID(operation string) string {
	return fmt.Sprintf("%s-%s", rabbitmqMetricPrefix, operation)
}

func getRedisOpID(operation string) string {
	return fmt.Sprintf("%s-%s", redisMetricPrefix, operation)
}

// IsInterfaceNil returns true if there is no value under the interface
func (eh *eventsHandler) IsInterfaceNil() bool {
	return eh == nil
}
