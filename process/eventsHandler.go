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
}

type eventsHandler struct {
	locker            LockService
	publisher         Publisher
	metricsHandler    common.StatusMetricsHandler
	eventsInterceptor EventsInterceptor
	checkDuplicates   bool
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
	shouldProcessPushEvents := eh.shouldProcessSaveBlockEvents(blockHash)
	if !shouldProcessPushEvents {
		return nil
	}

	err := eh.handleSaveBlockEventsLegacy(allEvents)
	if err != nil {
		eh.releaseProcessedMarker(common.PushLogsAndEvents, blockHash)
	}

	return err
}

func (eh *eventsHandler) handleSaveBlockEventsLegacy(allEvents data.ArgsSaveBlockData) error {
	eventsData, err := eh.eventsInterceptor.ProcessBlockEvents(&allEvents)
	if err != nil {
		return err
	}

	headerTimeStamp := eventsData.Header.GetTimeStamp()
	headerTimeStampMs := allEvents.HeaderTimeStampMs
	shardID := eventsData.Header.GetShardID()
	nonce := eventsData.Header.GetNonce()

	return eh.handleSaveBlockEvents(
		eventsData,
		headerTimeStamp,
		headerTimeStampMs,
		shardID,
		nonce,
	)
}

func (eh *eventsHandler) handleSaveBlockEvents(
	eventsData *data.InterceptorBlockData,
	headerTimeStamp uint64,
	headerTimeStampMs uint64,
	shardID uint32,
	nonce uint64,
) error {
	messages, err := createSaveBlockMessages(eventsData, headerTimeStamp, headerTimeStampMs, shardID, nonce)
	if err != nil {
		return err
	}

	// check all the messages before publishing any of them, so that a message which cannot be
	// published (for example, one that is too large) does not leave the block partially published
	err = eh.publisher.CheckSaveBlockMessages(messages)
	if err != nil {
		return err
	}

	return eh.publishSaveBlockMessages(messages)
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
		acquired := eh.tryLockV3BatchWithRetry(lockKey)
		if !acquired {
			log.Debug("received duplicate v3 block events while already being processed, skipping",
				"lock key", lockKey,
			)
			return nil
		}
		defer eh.unlockV3Batch(lockKey)
	}

	executionResultsData, err := eh.eventsInterceptor.ProcessBlockEventsV3(&allEvents)
	if err != nil {
		return err
	}

	shardID := allEvents.Header.GetShardID()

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

		err = eh.publisher.CheckSaveBlockMessages(messages)
		if err != nil {
			return err
		}

		resultsMessages = append(resultsMessages, messages)
	}

	for i, executionResultData := range executionResultsData {
		shouldProcess := eh.shouldProcessSaveBlockEvents(executionResultData.Hash)
		if !shouldProcess {
			continue
		}

		err = eh.publishSaveBlockMessages(resultsMessages[i])
		if err != nil {
			eh.releaseProcessedMarker(common.PushLogsAndEvents, executionResultData.Hash)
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

func (eh *eventsHandler) shouldProcessSaveBlockEvents(blockHash string) bool {
	shouldProcessEvents := true
	if eh.checkDuplicates {
		shouldProcessEvents = eh.tryCheckProcessedWithRetry(common.PushLogsAndEvents, blockHash)
	}

	if !shouldProcessEvents {
		log.Debug("received duplicated push events, skipping",
			"block hash", blockHash,
		)

		return false
	}

	return true
}

// HandleRevertEvents will handle revents events received from observer
func (eh *eventsHandler) HandleRevertEvents(revertBlock data.RevertBlock) error {
	if revertBlock.Hash == "" {
		log.Warn("received empty hash", "event", common.RevertBlockEvents,
			"will process", false,
		)
		return nil
	}

	shouldProcessRevert := true
	if eh.checkDuplicates {
		shouldProcessRevert = eh.tryCheckProcessedWithRetry(common.RevertBlockEvents, revertBlock.Hash)
	}

	if !shouldProcessRevert {
		log.Debug("received duplicated events, skipping", "event", common.RevertBlockEvents,
			"block hash", revertBlock.Hash,
		)
		return nil
	}

	log.Info("received", "event", common.RevertBlockEvents,
		"block hash", revertBlock.Hash,
		"shard", revertBlock.ShardID,
		"nonce", revertBlock.Nonce,
	)

	t := time.Now()
	err := eh.publisher.BroadcastRevert(revertBlock)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.RevertBlockEvents), time.Since(t))
	if err != nil {
		eh.releaseProcessedMarker(common.RevertBlockEvents, revertBlock.Hash)
	}

	return err
}

// HandleFinalizedEvents will handle finalized events received from observer
func (eh *eventsHandler) HandleFinalizedEvents(finalizedBlock data.FinalizedBlock) error {
	if finalizedBlock.Hash == "" {
		log.Warn("received empty hash", "event", common.FinalizedBlockEvents,
			"will process", false,
		)
		return nil
	}
	shouldProcessFinalized := true
	if eh.checkDuplicates {
		shouldProcessFinalized = eh.tryCheckProcessedWithRetry(common.FinalizedBlockEvents, finalizedBlock.Hash)
	}

	if !shouldProcessFinalized {
		log.Debug("received duplicated events, skipping", "event", common.FinalizedBlockEvents,
			"block hash", finalizedBlock.Hash,
		)
		return nil
	}

	log.Debug("received", "event", common.FinalizedBlockEvents,
		"block hash", finalizedBlock.Hash,
	)

	t := time.Now()
	err := eh.publisher.BroadcastFinalized(finalizedBlock)
	eh.metricsHandler.AddRequest(getRabbitOpID(common.FinalizedBlockEvents), time.Since(t))
	if err != nil {
		eh.releaseProcessedMarker(common.FinalizedBlockEvents, finalizedBlock.Hash)
	}

	return err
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

func (eh *eventsHandler) tryCheckProcessedWithRetry(id, blockHash string) bool {
	var err error
	var setSuccessful bool

	prefix := getPrefixLockerKey(id)
	key := prefix + blockHash

	for {
		t := time.Now()
		setSuccessful, err = eh.locker.IsEventProcessed(context.Background(), key)
		eh.metricsHandler.AddRequest(getRedisOpID(id), time.Since(t))

		if err == nil {
			break
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to check event in locker", "error", err.Error(), "has connection", hasConnection)
		waitBeforeLockerRetry(hasConnection)
	}

	log.Trace("locker", "event", id, "block hash", blockHash, "succeeded", setSuccessful)

	return setSuccessful
}

// releaseProcessedMarker removes the duplicates check marker of a block that could not be published,
// so that the block is published, and not skipped as a duplicate, when it is received again
func (eh *eventsHandler) releaseProcessedMarker(id, blockHash string) {
	if !eh.checkDuplicates {
		return
	}

	key := getPrefixLockerKey(id) + blockHash
	eh.unlockWithRetry(key, "processed marker")
}

func (eh *eventsHandler) tryLockV3BatchWithRetry(key string) bool {
	var err error
	var acquired bool

	for {
		acquired, err = eh.locker.TryLock(context.Background(), key)
		if err == nil {
			break
		}

		hasConnection := eh.locker.HasConnection(context.Background())
		log.Error("failed to acquire v3 batch lock", "error", err.Error(), "has connection", hasConnection)
		waitBeforeLockerRetry(hasConnection)
	}

	return acquired
}

func (eh *eventsHandler) unlockV3Batch(key string) {
	eh.unlockWithRetry(key, "v3 batch lock")
}

// unlockWithRetry deletes the provided key from the locker, retrying until it succeeds. Giving up is
// not an option: a processed marker that is left behind makes the retry of a failed block be
// skipped as a duplicate, and a v3 batch lock that is left behind makes the retries of the batch
// be skipped as already being processed. In both cases events would be lost.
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
