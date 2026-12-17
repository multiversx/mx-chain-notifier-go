package data

import (
	indexerData "github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/process/processors/tokeninfo"
)

// The block data is published as the elasticsearch indexer structures, which are embedded as they are. Only the
// fields whose data would be lost when marshalled are overridden: the fields marked with json "-" (such as the hashes
// of the transactions, which are the ids of the indexer documents) and the data held in unexported fields (such as
// the tokens). An overriding field has the same name as the field it hides.

// BlockData is the message published for an executed block: the indexer PreparedBlockUnit, as prepared by PrepareBlock
type BlockData struct {
	*indexerData.PreparedBlockUnit
	// BlockHash is hex encoded
	BlockHash      string
	Results        *BlockDataResults
	Logs           *BlockDataLogs
	OperationsTxs  []*BlockDataTransaction
	OperationsSCRs []*BlockDataScResult
}

// BlockDataResults is the indexer PreparedResults, with the hashes of the transactions, results and receipts
type BlockDataResults struct {
	*indexerData.PreparedResults
	Transactions []*BlockDataTransaction
	ScResults    []*BlockDataScResult
	Receipts     []*BlockDataReceipt
}

// BlockDataLogs is the indexer PreparedLogsResults, with the tokens and the ids of the logs and events
type BlockDataLogs struct {
	*indexerData.PreparedLogsResults
	Tokens                  []*BlockDataTokenInfo
	TokensSupply            []*BlockDataTokenInfo
	Delegators              map[string]*BlockDataDelegator
	TokensInfo              []*BlockDataTokenInfo
	TokenRolesAndProperties *BlockDataTokenRolesAndProperties
	DBLogs                  []*BlockDataLog
	DBEvents                []*BlockDataEvent
}

// BlockDataTokenRolesAndProperties holds the data of the indexer TokenRolesAndProperties, which is kept in unexported fields
type BlockDataTokenRolesAndProperties struct {
	Roles      map[string][]*tokeninfo.RoleData
	Properties []*tokeninfo.PropertiesData
}

// BlockDataTransaction is the indexer Transaction, with its hash and execution order
type BlockDataTransaction struct {
	*indexerData.Transaction
	Hash           string `json:"hash"`
	ExecutionOrder int    `json:"executionOrder"`
}

// BlockDataScResult is the indexer ScResult, with its hash, execution order and fee data
type BlockDataScResult struct {
	*indexerData.ScResult
	Hash             string `json:"hash"`
	ExecutionOrder   int    `json:"executionOrder"`
	InitialTxGasUsed uint64 `json:"initialTxGasUsed"`
	InitialTxFee     string `json:"initialTxFee"`
	GasRefunded      uint64 `json:"gasRefunded"`
}

// BlockDataReceipt is the indexer Receipt, with its hash
type BlockDataReceipt struct {
	*indexerData.Receipt
	Hash string `json:"hash"`
}

// BlockDataLog is the indexer Logs, with its id
type BlockDataLog struct {
	*indexerData.Logs
	ID string `json:"id"`
}

// BlockDataEvent is the indexer LogEvent, with its id
type BlockDataEvent struct {
	*indexerData.LogEvent
	ID string `json:"id"`
}

// BlockDataDelegator is the indexer Delegator, with its undelegate and withdraw data
type BlockDataDelegator struct {
	*indexerData.Delegator
	ShouldDelete    bool                      `json:"shouldDelete"`
	UnDelegateInfo  []*indexerData.UnDelegate `json:"unDelegateInfo"`
	WithdrawFundIDs []string                  `json:"withdrawFundIDs"`
}

// BlockDataTokenInfo is the indexer TokenInfo, with its ownership and dynamic changes
type BlockDataTokenInfo struct {
	*indexerData.TokenInfo
	TransferOwnership bool `json:"transferOwnership"`
	ChangeToDynamic   bool `json:"changeToDynamic"`
}
