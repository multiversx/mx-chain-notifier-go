package blockdata

import (
	"encoding/hex"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/check"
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

// NewBlockDataPreparer creates a component that prepares the data of a block with the elasticsearch indexer
// data processor. The indexer processors check the provided arguments.
func NewBlockDataPreparer(args ArgsBlockDataPreparer) (*blockDataPreparer, error) {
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
// an execution result of another header. Nothing is prepared for the payloads of the old format, which do not
// hold the block as received from the node.
func (bdp *blockDataPreparer) PrepareBlockData(args *data.ArgsSaveBlockData) map[string]*data.BlockData {
	if args.OutportBlock == nil {
		return nil
	}

	preparedBlock := bdp.indexerPreparer.PrepareBlock(&outport.OutportBlockWithHeader{
		OutportBlock: args.OutportBlock,
		Header:       args.Header,
	})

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

// the functions below add, to the indexer structures, the data that would be lost when they are marshalled

func convertUnit(unit *indexerData.PreparedBlockUnit) *data.BlockData {
	return &data.BlockData{
		PreparedBlockUnit: unit,
		BlockHash:         hex.EncodeToString(unit.BlockHash),
		Results:           convertResults(unit.Results),
		Logs:              convertLogs(unit.Logs),
		OperationsTxs:     convertAll(unit.OperationsTxs, convertTransaction),
		OperationsSCRs:    convertAll(unit.OperationsSCRs, convertScResult),
	}
}

func convertResults(results *indexerData.PreparedResults) *data.BlockDataResults {
	if results == nil {
		results = &indexerData.PreparedResults{}
	}

	return &data.BlockDataResults{
		PreparedResults: results,
		Transactions:    convertAll(results.Transactions, convertTransaction),
		ScResults:       convertAll(results.ScResults, convertScResult),
		Receipts: convertAll(results.Receipts, func(receipt *indexerData.Receipt) *data.BlockDataReceipt {
			return &data.BlockDataReceipt{Receipt: receipt, Hash: receipt.Hash}
		}),
	}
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

	converted := &data.BlockDataLogs{
		PreparedLogsResults: logs,
		Tokens:              convertTokensHandler(logs.Tokens),
		TokensSupply:        convertTokensHandler(logs.TokensSupply),
		Delegators:          delegators,
		TokensInfo:          convertAll(logs.TokensInfo, convertTokenInfo),
		DBLogs: convertAll(logs.DBLogs, func(dbLog *indexerData.Logs) *data.BlockDataLog {
			return &data.BlockDataLog{Logs: dbLog, ID: dbLog.ID}
		}),
		DBEvents: convertAll(logs.DBEvents, func(event *indexerData.LogEvent) *data.BlockDataEvent {
			return &data.BlockDataEvent{LogEvent: event, ID: event.ID}
		}),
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

	return convertAll(tokens.GetAll(), convertTokenInfo)
}

func convertTransaction(tx *indexerData.Transaction) *data.BlockDataTransaction {
	return &data.BlockDataTransaction{Transaction: tx, Hash: tx.Hash, ExecutionOrder: tx.ExecutionOrder}
}

func convertScResult(scr *indexerData.ScResult) *data.BlockDataScResult {
	return &data.BlockDataScResult{
		ScResult:         scr,
		Hash:             scr.Hash,
		ExecutionOrder:   scr.ExecutionOrder,
		InitialTxGasUsed: scr.InitialTxGasUsed,
		InitialTxFee:     scr.InitialTxFee,
		GasRefunded:      scr.GasRefunded,
	}
}

func convertTokenInfo(token *indexerData.TokenInfo) *data.BlockDataTokenInfo {
	return &data.BlockDataTokenInfo{TokenInfo: token, TransferOwnership: token.TransferOwnership, ChangeToDynamic: token.ChangeToDynamic}
}

// convertAll converts every item, and returns an empty list, not nil, if there are no items
func convertAll[T any, R any](items []T, convert func(T) R) []R {
	converted := make([]R, 0, len(items))
	for _, item := range items {
		converted = append(converted, convert(item))
	}

	return converted
}

// IsInterfaceNil returns true if there is no value under the interface
func (bdp *blockDataPreparer) IsInterfaceNil() bool {
	return bdp == nil
}
