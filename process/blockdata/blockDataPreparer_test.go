package blockdata

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core/pubkeyConverter"
	coreData "github.com/multiversx/mx-chain-core-go/data"
	"github.com/multiversx/mx-chain-core-go/data/alteredAccount"
	"github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/receipt"
	"github.com/multiversx/mx-chain-core-go/data/smartContractResult"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-core-go/hashing/blake2b"
	"github.com/multiversx/mx-chain-core-go/marshal"
	"github.com/multiversx/mx-chain-es-indexer-go/process/dataindexer"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	sender   = bytes.Repeat([]byte{1}, 32)
	receiver = bytes.Repeat([]byte{2}, 32)
)

func createMockArgs(t *testing.T) ArgsBlockDataPreparer {
	converter, err := pubkeyConverter.NewBech32PubkeyConverter(32, "erd")
	require.Nil(t, err)

	return ArgsBlockDataPreparer{
		PubKeyConverter: converter,
		Hasher:          blake2b.NewBlake2b(),
		Marshaller:      &marshal.GogoProtoMarshalizer{},
		Denomination:    18,
	}
}

// createBlock returns the miniblocks and the pool of a block with one transaction, which has a log with one event,
// one smart contract result and one receipt
func createBlock(txHash []byte) ([]*block.MiniBlock, *outport.TransactionPool) {
	scrHash := append([]byte("scr-"), txHash...)
	miniBlocks := []*block.MiniBlock{
		{
			TxHashes:        [][]byte{txHash},
			SenderShardID:   0,
			ReceiverShardID: 0,
			Type:            block.TxBlock,
		},
		{
			TxHashes:        [][]byte{scrHash},
			SenderShardID:   0,
			ReceiverShardID: 0,
			Type:            block.SmartContractResultBlock,
		},
	}
	pool := &outport.TransactionPool{
		Transactions: map[string]*outport.TxInfo{
			hex.EncodeToString(txHash): {
				Transaction: &transaction.Transaction{
					Nonce:    1,
					SndAddr:  sender,
					RcvAddr:  receiver,
					Value:    big.NewInt(1000),
					GasLimit: 50000,
					GasPrice: 1000000000,
				},
				FeeInfo:        &outport.FeeInfo{Fee: big.NewInt(0), InitialPaidFee: big.NewInt(0)},
				ExecutionOrder: 1,
			},
		},
		SmartContractResults: map[string]*outport.SCRInfo{
			hex.EncodeToString(scrHash): {
				SmartContractResult: &smartContractResult.SmartContractResult{
					Nonce:          2,
					SndAddr:        receiver,
					RcvAddr:        sender,
					Value:          big.NewInt(1),
					OriginalTxHash: txHash,
					PrevTxHash:     txHash,
				},
				FeeInfo:        &outport.FeeInfo{Fee: big.NewInt(0), InitialPaidFee: big.NewInt(0)},
				ExecutionOrder: 2,
			},
		},
		Receipts: map[string]*receipt.Receipt{
			hex.EncodeToString([]byte("receipt")): {
				Value:   big.NewInt(5),
				SndAddr: sender,
				TxHash:  txHash,
			},
		},
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString(txHash),
				Log: &transaction.Log{
					Address: sender,
					Events: []*transaction.Event{
						{
							Address:    sender,
							Identifier: []byte("completedTxEvent"),
							Topics:     [][]byte{txHash},
						},
					},
				},
			},
		},
	}

	return miniBlocks, pool
}

func createAlteredAccounts() map[string]*alteredAccount.AlteredAccount {
	return map[string]*alteredAccount.AlteredAccount{
		"erd1": {Address: "erd1", Balance: "1000", Nonce: 3},
	}
}

// blockDataJSON is the published message, as a consumer reads it. The keys of the indexer structures without json
// tags are the field names
type blockDataJSON struct {
	BlockHash  string
	Executed   bool
	HeaderData struct {
		Round   uint64
		ShardID uint32
	}
	Results struct {
		Transactions []map[string]interface{}
		ScResults    []map[string]interface{}
		Receipts     []map[string]interface{}
		TxHashFee    map[string]interface{}
	}
	Logs struct {
		Tokens           []interface{}
		TxHashStatusInfo map[string]interface{}
		DBLogs           []map[string]interface{}
		DBEvents         []map[string]interface{}
	}
	OperationsTxs   []map[string]interface{}
	OperationsSCRs  []map[string]interface{}
	AlteredAccounts map[string]interface{}
}

func checkBlockData(t *testing.T, blockData *data.BlockData, blockHash []byte, txHash []byte, round uint64) {
	require.NotNil(t, blockData)

	jsonBytes, err := json.Marshal(blockData)
	require.Nil(t, err)
	// the overridden fields are published once, with the data that the indexer fields would lose
	assert.Equal(t, 1, strings.Count(string(jsonBytes), `"Transactions"`))
	assert.Equal(t, 1, strings.Count(string(jsonBytes), `"BlockHash"`))
	// the fields that are not overridden come from the indexer structures
	assert.Contains(t, string(jsonBytes), `"TxHashFee"`)
	assert.Contains(t, string(jsonBytes), `"TxHashStatusInfo"`)
	assert.Contains(t, string(jsonBytes), `"ScDeploys"`)
	message := blockDataJSON{}
	require.Nil(t, json.Unmarshal(jsonBytes, &message))

	assert.Equal(t, hex.EncodeToString(blockHash), message.BlockHash)
	assert.True(t, message.Executed)
	assert.Equal(t, round, message.HeaderData.Round)

	// the hashes, the ids and the execution order are not marshalled by the indexer, they are added in the message
	require.Len(t, message.Results.Transactions, 1)
	tx := message.Results.Transactions[0]
	assert.Equal(t, hex.EncodeToString(txHash), tx["hash"])
	assert.Equal(t, float64(1), tx["executionOrder"])
	assert.Equal(t, "1000", tx["value"])

	require.Len(t, message.Results.ScResults, 1)
	scr := message.Results.ScResults[0]
	assert.Equal(t, hex.EncodeToString(append([]byte("scr-"), txHash...)), scr["hash"])
	assert.Equal(t, float64(2), scr["executionOrder"])

	require.Len(t, message.Results.Receipts, 1)
	assert.Equal(t, hex.EncodeToString([]byte("receipt")), message.Results.Receipts[0]["hash"])

	require.Len(t, message.Logs.DBLogs, 1)
	assert.Equal(t, hex.EncodeToString(txHash), message.Logs.DBLogs[0]["id"])
	require.Len(t, message.Logs.DBEvents, 1)
	assert.Equal(t, "completedTxEvent", message.Logs.DBEvents[0]["identifier"])
	assert.NotEmpty(t, message.Logs.DBEvents[0]["id"])
	assert.NotNil(t, message.Logs.Tokens)

	require.Len(t, message.OperationsTxs, 1)
	assert.Equal(t, hex.EncodeToString(txHash), message.OperationsTxs[0]["hash"])
	require.Len(t, message.OperationsSCRs, 1)

	require.Contains(t, message.AlteredAccounts, "erd1")
}

// createArgsSaveBlockData returns the saved block with the block as received from the node
func createArgsSaveBlockData(header coreData.HeaderHandler, headerHash []byte, outportBlock *outport.OutportBlock) *data.ArgsSaveBlockData {
	outportBlock.BlockData.HeaderHash = headerHash
	outportBlock.NumberOfShards = 3

	return &data.ArgsSaveBlockData{
		HeaderHash:   headerHash,
		Header:       header,
		OutportBlock: outportBlock,
	}
}

func TestNewBlockDataPreparer(t *testing.T) {
	t.Parallel()

	t.Run("nil pub key converter, the indexer processors should fail", func(t *testing.T) {
		args := createMockArgs(t)
		args.PubKeyConverter = nil
		preparer, err := NewBlockDataPreparer(args)
		assert.Nil(t, preparer)
		assert.Equal(t, dataindexer.ErrNilPubkeyConverter, err)
	})
	t.Run("should work", func(t *testing.T) {
		preparer, err := NewBlockDataPreparer(createMockArgs(t))
		assert.Nil(t, err)
		assert.False(t, preparer.IsInterfaceNil())
	})
}

func TestBlockDataPreparer_PrepareBlockData(t *testing.T) {
	t.Parallel()

	t.Run("before header v3, should prepare the header block", func(t *testing.T) {
		t.Parallel()

		preparer, err := NewBlockDataPreparer(createMockArgs(t))
		require.Nil(t, err)

		blockHash := []byte("blockHash")
		txHash := []byte("txHash")
		miniBlocks, pool := createBlock(txHash)

		blocksData := preparer.PrepareBlockData(createArgsSaveBlockData(
			&block.Header{Round: 7, ShardID: 0},
			blockHash,
			&outport.OutportBlock{
				BlockData:       &outport.BlockData{Body: &block.Body{MiniBlocks: miniBlocks}},
				TransactionPool: pool,
				AlteredAccounts: createAlteredAccounts(),
			},
		))

		require.Len(t, blocksData, 1)
		checkBlockData(t, blocksData[hex.EncodeToString(blockHash)], blockHash, txHash, 7)
	})

	t.Run("header v3, should prepare only the execution results", func(t *testing.T) {
		t.Parallel()

		preparer, err := NewBlockDataPreparer(createMockArgs(t))
		require.Nil(t, err)

		resultHash := []byte("resultHash")
		missingResultHash := []byte("missingResultHash")
		txHash := []byte("txHash")
		miniBlocks, pool := createBlock(txHash)

		header := &block.HeaderV3{
			Round: 10,
			ExecutionResults: []*block.ExecutionResult{
				{BaseExecutionResult: &block.BaseExecutionResult{HeaderHash: resultHash, HeaderRound: 9}},
				{BaseExecutionResult: &block.BaseExecutionResult{HeaderHash: missingResultHash, HeaderRound: 8}},
			},
		}

		blocksData := preparer.PrepareBlockData(createArgsSaveBlockData(
			header,
			[]byte("proposedHash"),
			&outport.OutportBlock{
				BlockData: &outport.BlockData{
					Body: &block.Body{},
					Results: map[string]*outport.ExecutionResultData{
						hex.EncodeToString(resultHash): {
							Body:            &block.Body{MiniBlocks: miniBlocks},
							TransactionPool: pool,
							AlteredAccounts: createAlteredAccounts(),
						},
					},
				},
				TransactionPool: &outport.TransactionPool{},
			},
		))

		require.Len(t, blocksData, 1)
		checkBlockData(t, blocksData[hex.EncodeToString(resultHash)], resultHash, txHash, 9)
	})

	t.Run("empty block should publish empty lists, not null", func(t *testing.T) {
		t.Parallel()

		preparer, err := NewBlockDataPreparer(createMockArgs(t))
		require.Nil(t, err)

		blockHash := []byte("blockHash")
		blocksData := preparer.PrepareBlockData(createArgsSaveBlockData(
			&block.Header{},
			blockHash,
			&outport.OutportBlock{
				BlockData:       &outport.BlockData{Body: &block.Body{}},
				TransactionPool: &outport.TransactionPool{},
			},
		))

		blockData := blocksData[hex.EncodeToString(blockHash)]
		require.NotNil(t, blockData)
		assert.Empty(t, blockData.Results.Transactions)
		assert.Empty(t, blockData.Logs.DBEvents)

		jsonBytes, err := json.Marshal(blockData)
		require.Nil(t, err)
		assert.Contains(t, string(jsonBytes), `"Transactions":[]`)
		assert.Contains(t, string(jsonBytes), `"DBEvents":[]`)
	})

	t.Run("payload of the old format, without the outport block, should prepare nothing", func(t *testing.T) {
		t.Parallel()

		preparer, err := NewBlockDataPreparer(createMockArgs(t))
		require.Nil(t, err)

		blocksData := preparer.PrepareBlockData(&data.ArgsSaveBlockData{
			HeaderHash: []byte("blockHash"),
			Header:     &block.Header{},
		})
		assert.Nil(t, blocksData)
	})
}
