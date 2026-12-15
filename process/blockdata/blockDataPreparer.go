package blockdata

import (
	"encoding/hex"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/hashing"
	"github.com/multiversx/mx-chain-core-go/marshal"
	indexerConfig "github.com/multiversx/mx-chain-es-indexer-go/config"
	indexerData "github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/process/dataprocessor"
	"github.com/multiversx/mx-chain-es-indexer-go/process/outputs"
	"github.com/multiversx/mx-chain-es-indexer-go/process/processors/converters"
	"github.com/multiversx/mx-chain-es-indexer-go/process/processors/logsevents"
	"github.com/multiversx/mx-chain-es-indexer-go/process/processors/operations"
	"github.com/multiversx/mx-chain-es-indexer-go/process/processors/transactions"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
)

const noOutputName = "notifier"

// ArgsBlockDataPreparer holds the arguments needed to create a block data preparer
type ArgsBlockDataPreparer struct {
	PubKeyConverter                     core.PubkeyConverter
	Hasher                              hashing.Hasher
	Marshaller                          marshal.Marshalizer
	Denomination                        int
	RelayedTransactionsV1V2DisableEpoch uint32
}

// indexerBlockPreparer is the elasticsearch indexer data processor, which prepares a block without any access to a database
type indexerBlockPreparer interface {
	PrepareBlock(obh *outport.OutportBlockWithHeader) *indexerData.PreparedBlock
}

// noOutput is needed only to create the indexer data processor, which requires an output. It is never called,
// since only PrepareBlock is used
type noOutput struct {
	outputs.BaseOutput
}

// IsInterfaceNil returns true if there is no value under the interface
func (no *noOutput) IsInterfaceNil() bool {
	return no == nil
}

type blockDataPreparer struct {
	indexerPreparer indexerBlockPreparer
}

// NewBlockDataPreparer creates a component that prepares the data of a block with PrepareBlock from the
// elasticsearch indexer
func NewBlockDataPreparer(args ArgsBlockDataPreparer) (*blockDataPreparer, error) {
	if check.IfNil(args.PubKeyConverter) {
		return nil, ErrNilPubKeyConverter
	}
	if check.IfNil(args.Hasher) {
		return nil, ErrNilHasher
	}
	if check.IfNil(args.Marshaller) {
		return nil, common.ErrNilMarshaller
	}

	balanceConverter, err := converters.NewBalanceConverter(args.Denomination)
	if err != nil {
		return nil, err
	}

	txsProc, err := transactions.NewTransactionsProcessor(&transactions.ArgsTransactionProcessor{
		AddressPubkeyConverter: args.PubKeyConverter,
		Hasher:                 args.Hasher,
		Marshalizer:            args.Marshaller,
		BalanceConverter:       balanceConverter,
		EnableEpochsConfig: indexerConfig.EnableEpochsConfig{
			RelayedTransactionsV1V2DisableEpoch: args.RelayedTransactionsV1V2DisableEpoch,
		},
	})
	if err != nil {
		return nil, err
	}

	logsEventsProc, err := logsevents.NewLogsAndEventsProcessor(logsevents.ArgsLogsAndEventsProcessor{
		PubKeyConverter:  args.PubKeyConverter,
		Marshalizer:      args.Marshaller,
		BalanceConverter: balanceConverter,
		Hasher:           args.Hasher,
	})
	if err != nil {
		return nil, err
	}

	operationsProc, err := operations.NewOperationsProcessor()
	if err != nil {
		return nil, err
	}

	indexerPreparer, err := dataprocessor.NewDataProcessor(dataprocessor.ArgDataProcessor{
		TransactionsProc:  txsProc,
		LogsAndEventsProc: logsEventsProc,
		OperationsProc:    operationsProc,
		Outputs:           []outputs.OutputWithPolicy{{Name: noOutputName, Output: &noOutput{}}},
	})
	if err != nil {
		return nil, err
	}

	return &blockDataPreparer{
		indexerPreparer: indexerPreparer,
	}, nil
}

// PrepareBlockData prepares the data of every executed block from the provided saved block, mapped by the hex
// encoded block hash. The block of a header v3 is not executed yet: its data is prepared when it is received as
// an execution result of another header.
func (bdp *blockDataPreparer) PrepareBlockData(args *data.ArgsSaveBlockData) map[string]*data.BlockData {
	preparedBlock := bdp.indexerPreparer.PrepareBlock(createOutportBlock(args))

	blocksData := make(map[string]*data.BlockData, len(preparedBlock.Units))
	for _, unit := range preparedBlock.Units {
		if !unit.Executed {
			continue
		}

		blockData := convertUnit(unit)
		blocksData[blockData.BlockHash] = blockData
	}

	return blocksData
}

// createOutportBlock creates the block received by the indexer from the saved block. The indexer expects a body
// and a transactions pool for the header and for every execution result, so the missing ones are set as empty
func createOutportBlock(args *data.ArgsSaveBlockData) *outport.OutportBlockWithHeader {
	body, _ := args.Body.(*block.Body)
	if body == nil {
		body = &block.Body{}
	}
	pool := args.TransactionsPool
	if pool == nil {
		pool = &outport.TransactionPool{}
	}

	results := make(map[string]*outport.ExecutionResultData, len(args.Results))
	for hash, result := range args.Results {
		if result == nil {
			continue
		}

		resultCopy := *result
		if resultCopy.Body == nil {
			resultCopy.Body = &block.Body{}
		}
		if resultCopy.TransactionPool == nil {
			resultCopy.TransactionPool = &outport.TransactionPool{}
		}
		results[hash] = &resultCopy
	}

	return &outport.OutportBlockWithHeader{
		OutportBlock: &outport.OutportBlock{
			ShardID: args.Header.GetShardID(),
			BlockData: &outport.BlockData{
				ShardID:              args.Header.GetShardID(),
				HeaderHash:           args.HeaderHash,
				Body:                 body,
				IntraShardMiniBlocks: args.IntraShardMiniBlocks,
				TimestampMs:          args.HeaderTimeStampMs,
				Results:              results,
			},
			TransactionPool: pool,
			AlteredAccounts: args.AlteredAccounts,
			NumberOfShards:  args.NumberOfShards,
		},
		Header: args.Header,
	}
}

func convertUnit(unit *indexerData.PreparedBlockUnit) *data.BlockData {
	return &data.BlockData{
		PreparedBlockUnit: unit,
		BlockHash:         hex.EncodeToString(unit.BlockHash),
		Results:           convertResults(unit.Results),
		Logs:              convertLogs(unit.Logs),
		OperationsTxs:     convertTransactions(unit.OperationsTxs),
		OperationsSCRs:    convertScResults(unit.OperationsSCRs),
	}
}

func convertResults(results *indexerData.PreparedResults) *data.BlockDataResults {
	if results == nil {
		results = &indexerData.PreparedResults{}
	}

	receipts := make([]*data.BlockDataReceipt, 0, len(results.Receipts))
	for _, receipt := range results.Receipts {
		receipts = append(receipts, &data.BlockDataReceipt{Receipt: receipt, Hash: receipt.Hash})
	}

	return &data.BlockDataResults{
		PreparedResults: results,
		Transactions:    convertTransactions(results.Transactions),
		ScResults:       convertScResults(results.ScResults),
		Receipts:        receipts,
	}
}

func convertTransactions(txs []*indexerData.Transaction) []*data.BlockDataTransaction {
	converted := make([]*data.BlockDataTransaction, 0, len(txs))
	for _, tx := range txs {
		converted = append(converted, &data.BlockDataTransaction{
			Transaction:    tx,
			Hash:           tx.Hash,
			ExecutionOrder: tx.ExecutionOrder,
		})
	}

	return converted
}

func convertScResults(scrs []*indexerData.ScResult) []*data.BlockDataScResult {
	converted := make([]*data.BlockDataScResult, 0, len(scrs))
	for _, scr := range scrs {
		converted = append(converted, &data.BlockDataScResult{
			ScResult:         scr,
			Hash:             scr.Hash,
			ExecutionOrder:   scr.ExecutionOrder,
			InitialTxGasUsed: scr.InitialTxGasUsed,
			InitialTxFee:     scr.InitialTxFee,
			GasRefunded:      scr.GasRefunded,
		})
	}

	return converted
}

func convertLogs(logs *indexerData.PreparedLogsResults) *data.BlockDataLogs {
	if logs == nil {
		logs = &indexerData.PreparedLogsResults{}
	}

	delegators := make(map[string]*data.BlockDataDelegator, len(logs.Delegators))
	for key, delegator := range logs.Delegators {
		delegators[key] = &data.BlockDataDelegator{
			Delegator:       delegator,
			ShouldDelete:    delegator.ShouldDelete,
			UnDelegateInfo:  delegator.UnDelegateInfo,
			WithdrawFundIDs: delegator.WithdrawFundIDs,
		}
	}

	dbLogs := make([]*data.BlockDataLog, 0, len(logs.DBLogs))
	for _, dbLog := range logs.DBLogs {
		dbLogs = append(dbLogs, &data.BlockDataLog{Logs: dbLog, ID: dbLog.ID})
	}

	dbEvents := make([]*data.BlockDataEvent, 0, len(logs.DBEvents))
	for _, event := range logs.DBEvents {
		dbEvents = append(dbEvents, &data.BlockDataEvent{LogEvent: event, ID: event.ID})
	}

	converted := &data.BlockDataLogs{
		PreparedLogsResults: logs,
		Tokens:              convertTokensHandler(logs.Tokens),
		TokensSupply:        convertTokensHandler(logs.TokensSupply),
		Delegators:          delegators,
		TokensInfo:          convertTokens(logs.TokensInfo),
		DBLogs:              dbLogs,
		DBEvents:            dbEvents,
	}
	if logs.TokenRolesAndProperties != nil {
		converted.TokenRolesAndProperties = &data.BlockDataTokenRolesAndProperties{
			Roles:      logs.TokenRolesAndProperties.GetRoles(),
			Properties: logs.TokenRolesAndProperties.GetAllTokensWithProperties(),
		}
	}

	return converted
}

// the tokens handlers keep the tokens in unexported fields, which are not marshalled
func convertTokensHandler(tokens indexerData.TokensHandler) []*data.BlockDataTokenInfo {
	if check.IfNil(tokens) {
		return make([]*data.BlockDataTokenInfo, 0)
	}

	return convertTokens(tokens.GetAll())
}

func convertTokens(tokens []*indexerData.TokenInfo) []*data.BlockDataTokenInfo {
	converted := make([]*data.BlockDataTokenInfo, 0, len(tokens))
	for _, token := range tokens {
		converted = append(converted, &data.BlockDataTokenInfo{
			TokenInfo:         token,
			TransferOwnership: token.TransferOwnership,
			ChangeToDynamic:   token.ChangeToDynamic,
		})
	}

	return converted
}

// IsInterfaceNil returns true if there is no value under the interface
func (bdp *blockDataPreparer) IsInterfaceNil() bool {
	return bdp == nil
}
