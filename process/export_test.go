package process

import (
	"encoding/hex"

	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/stateChange"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-notifier-go/data"
)

// WasEventProcessedWithRetry exports internal method for testing
func (eh *eventsHandler) WasEventProcessedWithRetry(id, key string) bool {
	return eh.wasEventProcessedWithRetry(id, key)
}

// HandlePushEvents -
func (eh *eventsHandler) HandlePushEvents(events data.BlockEvents) error {
	return eh.handlePushEvents(events)
}

// HandleBlockTxs -
func (eh *eventsHandler) HandleBlockTxs(blockTxs data.BlockTxs) {
	eh.handleBlockTxs(blockTxs)
}

// HandleBlockScrs -
func (eh *eventsHandler) HandleBlockScrs(blockScrs data.BlockScrs) {
	eh.handleBlockScrs(blockScrs)
}

// HandleBlockEventsWithOrder -
func (eh *eventsHandler) HandleBlockEventsWithOrder(blockTxs data.BlockEventsWithOrder) {
	eh.handleBlockEventsWithOrder(blockTxs)
}

// ProcessEventOnce -
func (eh *eventsHandler) ProcessEventOnce(id, blockHash string, process func() error) error {
	return eh.processEventOnce(id, blockHash, process)
}

// GetLogEventsFromTransactionsPool exports internal method for testing
func (ei *eventsInterceptor) GetLogEventsFromTransactionsPool(logs []*transaction.LogData) []data.Event {
	return ei.getLogEventsFromTransactionsPool(logs)
}

// GetStateAccessesPerAccounts -
func (ei *eventsInterceptor) GetStateAccessesPerAccounts(eventsData *data.ArgsSaveBlockData) map[string]*stateChange.StateAccesses {
	return ei.getStateAccessesPerAccounts(eventsData, hex.EncodeToString(eventsData.HeaderHash), eventsData.TransactionsPool)
}

// GetStateAccessesPerAccountsV3 -
func (ei *eventsInterceptor) GetStateAccessesPerAccountsV3(eventsData *data.ArgsSaveBlockData) map[string]*stateChange.StateAccesses {
	return ei.getStateAccessesPerAccountsV3(eventsData, hex.EncodeToString(eventsData.HeaderHash), eventsData.TransactionsPool)
}

// BaseNilEventsDataCheks -
func BaseNilEventsDataCheks(eventsData *data.ArgsSaveBlockData) error {
	return baseNilEventsDataChecks(eventsData)
}

// GetTxsWithOrder exports internal method for testing
func GetTxsWithOrder(transactionsPool *outport.TransactionPool) []txWithOrder {
	return getTxsWithOrder(transactionsPool)
}
