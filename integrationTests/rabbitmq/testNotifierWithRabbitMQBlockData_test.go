package rabbitmq

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"testing"
	"time"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/alteredAccount"
	"github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/smartContractResult"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/integrationTests"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const blockDataExchange = "blockdata"

var (
	blockDataSender   = bytes.Repeat([]byte{1}, 32)
	blockDataReceiver = bytes.Repeat([]byte{2}, 32)
)

// blockDataMessage is the published block data, as a consumer reads it
type blockDataMessage struct {
	BlockHash  string
	Executed   bool
	HeaderData struct {
		Round   uint64
		ShardID uint32
	}
	Results struct {
		Transactions []map[string]interface{}
		ScResults    []map[string]interface{}
	}
	Logs struct {
		DBLogs   []map[string]interface{}
		DBEvents []map[string]interface{}
	}
	OperationsTxs   []map[string]interface{}
	AlteredAccounts map[string]*alteredAccount.AlteredAccount
}

func TestNotifierWithRabbitMQ_BlockData(t *testing.T) {
	t.Run("with http observer connnector", func(t *testing.T) {
		testNotifierWithRabbitMQBlockData(t, common.HTTPConnectorType)
	})

	t.Run("with ws observer connnector", func(t *testing.T) {
		testNotifierWithRabbitMQBlockData(t, common.WSObsConnectorType)
	})
}

func testNotifierWithRabbitMQBlockData(t *testing.T, observerType string) {
	cfg := integrationTests.GetDefaultConfigs()
	cfg.MainConfig.General.CheckDuplicates = true
	cfg.MainConfig.BlockData.Enabled = true
	cfg.MainConfig.BlockData.Denomination = 18
	cfg.MainConfig.RabbitMQ.BlockDataExchange.Name = blockDataExchange
	cfg.MainConfig.RabbitMQ.BlockDataExchange.Type = "fanout"
	notifier, err := integrationTests.NewTestNotifierWithRabbitMq(cfg.MainConfig)
	require.Nil(t, err)

	client, err := integrationTests.CreateObserverConnector(notifier.Facade, observerType, common.MessageQueuePublisherType, common.PayloadV1)
	require.Nil(t, err)
	defer func() {
		_ = client.Close()
	}()

	// wait for components to start
	time.Sleep(time.Second * 5)

	_ = notifier.Publisher.Run()
	defer func() {
		_ = notifier.Publisher.Close()
	}()

	legacyTxHash := []byte("legacyTxHash")
	legacyBlock := createLegacyBlockWithTxs([]byte("legacyHeaderHash"), legacyTxHash)
	// the second push is a duplicate, the block data should be published only once
	require.Nil(t, client.PushEventsRequest(legacyBlock))
	require.Nil(t, client.PushEventsRequest(legacyBlock))

	published := waitForBlockData(t, notifier.RabbitMQClient, 1)
	checkBlockDataMessage(t, published[0], []byte("legacyHeaderHash"), legacyTxHash)

	// the block of the header v3 is not executed yet, only its execution results are published
	resultTxHash1, resultTxHash2 := []byte("resultTxHash1"), []byte("resultTxHash2")
	v3Block := createV3BlockWithTxs([]byte("v3HeaderHash"), map[string][]byte{
		"execBlockHash1": resultTxHash1,
		"execBlockHash2": resultTxHash2,
	})
	require.Nil(t, client.PushEventsRequest(v3Block))
	require.Nil(t, client.PushEventsRequest(v3Block))

	published = waitForBlockData(t, notifier.RabbitMQClient, 3)
	publishedByHash := map[string]blockDataMessage{
		published[1].BlockHash: published[1],
		published[2].BlockHash: published[2],
	}
	require.Len(t, publishedByHash, 2)
	checkBlockDataMessage(t, publishedByHash[hex.EncodeToString([]byte("execBlockHash1"))], []byte("execBlockHash1"), resultTxHash1)
	checkBlockDataMessage(t, publishedByHash[hex.EncodeToString([]byte("execBlockHash2"))], []byte("execBlockHash2"), resultTxHash2)

	// the other exchanges are still published
	entries := notifier.RabbitMQClient.GetEntries()
	assert.Contains(t, entries, cfg.MainConfig.RabbitMQ.EventsExchange.Name)
	assert.Contains(t, entries, cfg.MainConfig.RabbitMQ.BlockTxsExchange.Name)
}

func waitForBlockData(t *testing.T, rabbitClient *mocks.RabbitClientMock, numExpected int) []blockDataMessage {
	var published [][]byte
	require.Eventually(t, func() bool {
		published = getPublishedBlockData(rabbitClient)
		return len(published) >= numExpected
	}, time.Second*5, time.Millisecond*50)

	// give the duplicates time to be (wrongly) published, then check that they were not
	time.Sleep(time.Millisecond * 200)
	published = getPublishedBlockData(rabbitClient)
	require.Len(t, published, numExpected)

	messages := make([]blockDataMessage, 0, len(published))
	for _, body := range published {
		message := blockDataMessage{}
		require.Nil(t, json.Unmarshal(body, &message))
		messages = append(messages, message)
	}

	return messages
}

func getPublishedBlockData(rabbitClient *mocks.RabbitClientMock) [][]byte {
	publishings := rabbitClient.GetPublished(blockDataExchange)
	bodies := make([][]byte, 0, len(publishings))
	for _, publishing := range publishings {
		bodies = append(bodies, publishing.Body)
	}

	return bodies
}

func checkBlockDataMessage(t *testing.T, message blockDataMessage, blockHash []byte, txHash []byte) {
	hexTxHash := hex.EncodeToString(txHash)
	scrHash := hex.EncodeToString(append([]byte("scr-"), txHash...))

	assert.Equal(t, hex.EncodeToString(blockHash), message.BlockHash)
	assert.True(t, message.Executed)
	assert.Equal(t, uint32(0), message.HeaderData.ShardID)

	require.Len(t, message.Results.Transactions, 1)
	assert.Equal(t, hexTxHash, message.Results.Transactions[0]["hash"])
	assert.Equal(t, float64(1), message.Results.Transactions[0]["executionOrder"])
	assert.NotEmpty(t, message.Results.Transactions[0]["sender"])

	require.Len(t, message.Results.ScResults, 1)
	assert.Equal(t, scrHash, message.Results.ScResults[0]["hash"])
	assert.Equal(t, float64(2), message.Results.ScResults[0]["executionOrder"])

	require.Len(t, message.Logs.DBLogs, 1)
	assert.Equal(t, hexTxHash, message.Logs.DBLogs[0]["id"])
	require.Len(t, message.Logs.DBEvents, 1)
	assert.NotEmpty(t, message.Logs.DBEvents[0]["id"])

	assert.NotEmpty(t, message.OperationsTxs)
	require.Contains(t, message.AlteredAccounts, "erd1")
	assert.Equal(t, "1000", message.AlteredAccounts["erd1"].Balance)
}

func createLegacyBlockWithTxs(headerHash []byte, txHash []byte) *outport.OutportBlock {
	header := &block.HeaderV2{
		Header: &block.Header{
			Nonce: 1,
			Round: 1,
		},
	}
	headerBytes, _ := json.Marshal(header)
	miniBlocks, pool := createBlockDataTxs(txHash)

	return &outport.OutportBlock{
		BlockData: &outport.BlockData{
			HeaderBytes: headerBytes,
			HeaderType:  string(core.ShardHeaderV2),
			HeaderHash:  headerHash,
			Body:        &block.Body{MiniBlocks: miniBlocks},
		},
		TransactionPool:      pool,
		HeaderGasConsumption: &outport.HeaderGasConsumption{},
		AlteredAccounts:      createBlockDataAlteredAccounts(),
		NumberOfShards:       3,
	}
}

func createV3BlockWithTxs(headerHash []byte, txHashByResultHash map[string][]byte) *outport.OutportBlock {
	header := &block.HeaderV3{
		Nonce: 2,
		Round: 2,
	}
	results := make(map[string]*outport.ExecutionResultData)
	for resultHash, txHash := range txHashByResultHash {
		header.ExecutionResults = append(header.ExecutionResults, &block.ExecutionResult{
			BaseExecutionResult: &block.BaseExecutionResult{HeaderHash: []byte(resultHash), HeaderNonce: 1, HeaderRound: 1},
		})

		miniBlocks, pool := createBlockDataTxs(txHash)
		results[hex.EncodeToString([]byte(resultHash))] = &outport.ExecutionResultData{
			Body:                 &block.Body{MiniBlocks: miniBlocks},
			TransactionPool:      pool,
			HeaderGasConsumption: &outport.HeaderGasConsumption{},
			AlteredAccounts:      createBlockDataAlteredAccounts(),
		}
	}
	headerBytes, _ := json.Marshal(header)

	return &outport.OutportBlock{
		BlockData: &outport.BlockData{
			HeaderBytes: headerBytes,
			HeaderType:  string(core.ShardHeaderV3),
			HeaderHash:  headerHash,
			Body:        &block.Body{},
			Results:     results,
		},
		TransactionPool:      &outport.TransactionPool{},
		HeaderGasConsumption: &outport.HeaderGasConsumption{},
		NumberOfShards:       3,
	}
}

// createBlockDataTxs creates an intra shard transaction with a smart contract result and a log
func createBlockDataTxs(txHash []byte) ([]*block.MiniBlock, *outport.TransactionPool) {
	scrHash := append([]byte("scr-"), txHash...)
	miniBlocks := []*block.MiniBlock{
		{TxHashes: [][]byte{txHash}, Type: block.TxBlock},
		{TxHashes: [][]byte{scrHash}, Type: block.SmartContractResultBlock},
	}
	pool := &outport.TransactionPool{
		Transactions: map[string]*outport.TxInfo{
			hex.EncodeToString(txHash): {
				Transaction: &transaction.Transaction{
					Nonce:    1,
					SndAddr:  blockDataSender,
					RcvAddr:  blockDataReceiver,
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
					SndAddr:        blockDataReceiver,
					RcvAddr:        blockDataSender,
					Value:          big.NewInt(1),
					OriginalTxHash: txHash,
					PrevTxHash:     txHash,
				},
				FeeInfo:        &outport.FeeInfo{Fee: big.NewInt(0), InitialPaidFee: big.NewInt(0)},
				ExecutionOrder: 2,
			},
		},
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString(txHash),
				Log: &transaction.Log{
					Address: blockDataSender,
					Events: []*transaction.Event{
						{Address: blockDataSender, Identifier: []byte("completedTxEvent"), Topics: [][]byte{txHash}},
					},
				},
			},
		},
	}

	return miniBlocks, pool
}

func createBlockDataAlteredAccounts() map[string]*alteredAccount.AlteredAccount {
	return map[string]*alteredAccount.AlteredAccount{
		"erd1": {Address: "erd1", Balance: "1000", Nonce: 3},
	}
}
