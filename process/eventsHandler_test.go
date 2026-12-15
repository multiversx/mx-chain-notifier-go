package process_test

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/multiversx/mx-chain-core-go/core/check"
	"github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/smartContractResult"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-notifier-go/common"
	"github.com/multiversx/mx-chain-notifier-go/data"
	"github.com/multiversx/mx-chain-notifier-go/mocks"
	"github.com/multiversx/mx-chain-notifier-go/process"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func createMockEventsHandlerArgs() process.ArgsEventsHandler {
	return process.ArgsEventsHandler{
		Locker: &mocks.LockerStub{
			HasConnectionCalled: func(ctx context.Context) bool {
				return true
			},
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return false, nil
			},
		},
		Publisher:            &mocks.PublisherStub{},
		StatusMetricsHandler: &mocks.StatusMetricsStub{},
		EventsInterceptor:    &mocks.EventsInterceptorStub{},
	}
}

func TestNewEventsHandler(t *testing.T) {
	t.Parallel()

	t.Run("nil locker service", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.Locker = nil

		eventsHandler, err := process.NewEventsHandler(args)
		require.Equal(t, process.ErrNilLockService, err)
		require.True(t, check.IfNil(eventsHandler))
	})

	t.Run("nil publisher", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.Publisher = nil

		eventsHandler, err := process.NewEventsHandler(args)
		require.Equal(t, process.ErrNilPublisherService, err)
		require.Nil(t, eventsHandler)
	})

	t.Run("nil status metrics handler", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.StatusMetricsHandler = nil

		eventsHandler, err := process.NewEventsHandler(args)
		require.Equal(t, common.ErrNilStatusMetricsHandler, err)
		require.Nil(t, eventsHandler)
	})

	t.Run("nil events interceptor", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.EventsInterceptor = nil

		eventsHandler, err := process.NewEventsHandler(args)
		require.Equal(t, process.ErrNilEventsInterceptor, err)
		require.Nil(t, eventsHandler)
	})

	t.Run("should work", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)
		require.NotNil(t, eventsHandler)
	})
}

func TestHandleSaveBlockEvents_ShouldFail(t *testing.T) {
	t.Parallel()

	t.Run("duplicated events, should return early", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true

		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return true, nil
			},
		}

		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				require.Fail(t, "should have not been called")
				return nil, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			Header: &block.HeaderV2{},
		})
		require.Nil(t, err)
	})

	t.Run("nil events header, should fail", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true

		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return false, nil
			},
		}

		expectedErr := errors.New("expected err")
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return nil, expectedErr
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		blockData := data.ArgsSaveBlockData{
			Header: nil,
		}

		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Equal(t, process.ErrNilBlockHeader, err)
	})

	t.Run("failed to pre-process events, should fail", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true

		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return false, nil
			},
		}

		expectedErr := errors.New("expected err")
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return nil, expectedErr
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		blockData := data.ArgsSaveBlockData{
			Header: &block.HeaderV2{},
		}

		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Equal(t, expectedErr, err)
	})
}

func TestHandleSaveBlockEvents_ShouldWork(t *testing.T) {
	t.Parallel()

	blockHash := "blockHash1"
	txs := map[string]*outport.TxInfo{
		"hash1": {
			Transaction: &transaction.Transaction{
				Nonce: 1,
			},
			ExecutionOrder: 1,
		},
	}
	scrs := map[string]*outport.SCRInfo{
		"hash2": {
			SmartContractResult: &smartContractResult.SmartContractResult{
				Nonce: 2,
			},
		},
	}
	logData := []*transaction.LogData{
		{
			Log: &transaction.Log{
				Address: []byte("logaddr1"),
				Events:  []*transaction.Event{},
			},
			TxHash: "logHash1",
		},
	}

	logEvents := []data.Event{
		{
			Address: "addr1",
		},
	}

	expTxs := map[string]*transaction.Transaction{
		"hash1": {
			Nonce: 1,
		},
	}
	expScrs := map[string]*smartContractResult.SmartContractResult{
		"hash2": {
			Nonce: 2,
		},
	}

	expTxsData := data.BlockTxs{
		Hash: blockHash,
		Txs:  expTxs,
	}
	expScrsData := data.BlockScrs{
		Hash: blockHash,
		Scrs: expScrs,
	}
	expLogEvents := data.BlockEvents{
		Hash:    blockHash,
		Events:  logEvents,
		ShardID: 2,
	}

	expTxsWithOrder := map[string]*outport.TxInfo{
		"hash1": {
			Transaction: &transaction.Transaction{
				Nonce: 1,
			},
			ExecutionOrder: 1,
		},
	}
	expScrsWithOrder := map[string]*outport.SCRInfo{
		"hash2": {
			SmartContractResult: &smartContractResult.SmartContractResult{
				Nonce: 2,
			},
		},
	}
	expTxsWithOrderData := data.BlockEventsWithOrder{
		Hash:    blockHash,
		ShardID: 2,
		Txs:     expTxsWithOrder,
		Scrs:    expScrsWithOrder,
		Events:  logEvents,
	}

	t.Run("should work before header v3", func(t *testing.T) {
		t.Parallel()

		header := &block.HeaderV2{
			Header: &block.Header{
				ShardID: 2,
			},
		}

		pushWasCalled := false
		txsWasCalled := false
		scrsWasCalled := false
		blockEventsWithOrderWasCalled := false

		args := createMockEventsHandlerArgs()

		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{
					Hash:          blockHash,
					Header:        header,
					Txs:           expTxs,
					Scrs:          expScrs,
					LogEvents:     logEvents,
					TxsWithOrder:  expTxsWithOrder,
					ScrsWithOrder: expScrsWithOrder,
				}, nil
			},
		}

		args.Publisher = &mocks.PublisherStub{
			BroadcastCalled: func(events data.BlockEvents) {
				pushWasCalled = true
				assert.Equal(t, expLogEvents, events)
			},
			BroadcastTxsCalled: func(event data.BlockTxs) {
				txsWasCalled = true
				assert.Equal(t, expTxsData, event)
			},
			BroadcastScrsCalled: func(event data.BlockScrs) {
				scrsWasCalled = true
				assert.Equal(t, expScrsData, event)
			},
			BroadcastBlockEventsWithOrderCalled: func(event data.BlockEventsWithOrder) {
				blockEventsWithOrderWasCalled = true
				assert.Equal(t, expTxsWithOrderData, event)
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		blockData := data.ArgsSaveBlockData{
			HeaderHash: []byte(blockHash),
			TransactionsPool: &outport.TransactionPool{
				Transactions:         txs,
				SmartContractResults: scrs,
				Logs:                 logData,
			},
			Header: header,
		}

		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Nil(t, err)

		assert.True(t, pushWasCalled)
		assert.True(t, txsWasCalled)
		assert.True(t, scrsWasCalled)
		assert.True(t, blockEventsWithOrderWasCalled)
	})

	t.Run("should work with header v3", func(t *testing.T) {
		t.Parallel()

		header := &block.HeaderV3{
			ShardID: 2,
		}

		pushWasCalled := false
		txsWasCalled := false
		scrsWasCalled := false
		blockEventsWithOrderWasCalled := false

		args := createMockEventsHandlerArgs()

		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				assert.Fail(t, "should have not been called")
				return &data.InterceptorBlockData{}, nil
			},
			ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
				return []*data.InterceptorBlockData{
					{
						Hash:          blockHash,
						Header:        header,
						Txs:           expTxs,
						Scrs:          expScrs,
						LogEvents:     logEvents,
						TxsWithOrder:  expTxsWithOrder,
						ScrsWithOrder: expScrsWithOrder,
					},
				}, nil
			},
		}

		args.Publisher = &mocks.PublisherStub{
			BroadcastCalled: func(events data.BlockEvents) {
				pushWasCalled = true
				assert.Equal(t, expLogEvents, events)
			},
			BroadcastTxsCalled: func(event data.BlockTxs) {
				txsWasCalled = true
				assert.Equal(t, expTxsData, event)
			},
			BroadcastScrsCalled: func(event data.BlockScrs) {
				scrsWasCalled = true
				assert.Equal(t, expScrsData, event)
			},
			BroadcastBlockEventsWithOrderCalled: func(event data.BlockEventsWithOrder) {
				blockEventsWithOrderWasCalled = true
				assert.Equal(t, expTxsWithOrderData, event)
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		blockData := data.ArgsSaveBlockData{
			HeaderHash: []byte(blockHash),
			TransactionsPool: &outport.TransactionPool{
				Transactions:         txs,
				SmartContractResults: scrs,
				Logs:                 logData,
			},
			Header: header,
		}

		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Nil(t, err)

		assert.True(t, pushWasCalled)
		assert.True(t, txsWasCalled)
		assert.True(t, scrsWasCalled)
		assert.True(t, blockEventsWithOrderWasCalled)
	})
}

func TestHandleSaveBlockEventsV3_PartialFailure(t *testing.T) {
	t.Parallel()

	header := &block.HeaderV3{ShardID: 2}
	okBlock := &data.InterceptorBlockData{
		Hash:      "execHash1",
		Header:    header,
		LogEvents: []data.Event{{Address: "addr1"}},
		Nonce:     1,
	}
	// this entry has a nil Header, so its messages cannot be built: it stands for an execution result that
	// can never be published. It comes after okBlock, so a check made one result at a time would publish
	// okBlock first
	failingBlock := &data.InterceptorBlockData{
		Hash:  "execHash2",
		Nonce: 2,
	}

	locker := mocks.NewLockerMock()
	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			return []*data.InterceptorBlockData{okBlock, failingBlock}, nil
		},
	}

	pushCalls := 0
	args.Publisher = &mocks.PublisherStub{
		BroadcastCalled: func(events data.BlockEvents) {
			pushCalls++
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: []byte("proposedHeaderHash"),
		Header:     header,
	}

	// the delivery stalls on the failing result: nothing is published and no marker is claimed, on every retry
	for i := 0; i < 2; i++ {
		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Equal(t, process.ErrNilBlockHeader, err)
		require.Equal(t, 0, pushCalls)
		require.False(t, locker.HasKey("execHash1"))
		require.False(t, locker.HasKey("execHash2"))
	}
}

func TestHandleSaveBlockEventsV3_ConcurrentDuplicateDeliveries_NoInterleaving(t *testing.T) {
	t.Parallel()

	header := &block.HeaderV3{ShardID: 1}

	const numExecResults = 5
	execResults := make([]*data.InterceptorBlockData, 0, numExecResults)
	for i := 1; i <= numExecResults; i++ {
		execResults = append(execResults, &data.InterceptorBlockData{
			Hash:      fmt.Sprintf("execHash%d", i),
			Header:    header,
			LogEvents: []data.Event{{Address: fmt.Sprintf("addr%d", i)}},
			Nonce:     uint64(i),
		})
	}

	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true

	args.Locker = mocks.NewLockerMock()

	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			return execResults, nil
		},
	}

	var publishMu sync.Mutex
	var publishedNonces []uint64
	args.Publisher = &mocks.PublisherStub{
		BroadcastCalled: func(events data.BlockEvents) {
			// give a racing goroutine that (incorrectly) skipped the lock a
			// chance to interleave its own publishes here
			time.Sleep(time.Millisecond)

			publishMu.Lock()
			defer publishMu.Unlock()

			for _, execResult := range execResults {
				if execResult.Hash == events.Hash {
					publishedNonces = append(publishedNonces, execResult.Nonce)
				}
			}
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: []byte("proposedHeaderHash"),
		Header:     header,
	}

	const numConcurrentDeliveries = 5
	errs := make(chan error, numConcurrentDeliveries)
	wg := &sync.WaitGroup{}
	wg.Add(numConcurrentDeliveries)
	for i := 0; i < numConcurrentDeliveries; i++ {
		go func() {
			defer wg.Done()
			errs <- eventsHandler.HandleSaveBlockEvents(blockData)
		}()
	}
	wg.Wait()
	close(errs)

	// a delivery that finds the batch being processed gets an error, so that it is sent again
	for errDelivery := range errs {
		if errDelivery != nil {
			require.True(t, errors.Is(errDelivery, process.ErrEventInProgress))
		}
	}

	require.Equal(t, numExecResults, len(publishedNonces))
	for i, nonce := range publishedNonces {
		require.Equal(t, uint64(i+1), nonce)
	}
}

func TestProcessEventOnce(t *testing.T) {
	t.Parallel()

	t.Run("duplicates check disabled, should always process", func(t *testing.T) {
		t.Parallel()

		locker := mocks.NewLockerMock()
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = false
		args.Locker = locker

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		numCalls := 0
		for i := 0; i < 2; i++ {
			err = eventsHandler.ProcessEventOnce(common.PushLogsAndEvents, "hash", func() error {
				numCalls++
				return nil
			})
			require.Nil(t, err)
		}
		require.Equal(t, 2, numCalls)
		require.False(t, locker.HasKey("hash"))
	})

	t.Run("should process once, and skip duplicates", func(t *testing.T) {
		t.Parallel()

		locker := mocks.NewLockerMock()
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = locker

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		numCalls := 0
		for i := 0; i < 2; i++ {
			err = eventsHandler.ProcessEventOnce(common.RevertBlockEvents, "hash", func() error {
				numCalls++
				return nil
			})
			require.Nil(t, err)
		}
		require.Equal(t, 1, numCalls)
		require.True(t, locker.HasKey("revert_hash"))
		require.False(t, locker.HasKey("eventlock_revert_hash"))
	})

	t.Run("failed process should not set the marker", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("expected error")
		locker := mocks.NewLockerMock()
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = locker

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.ProcessEventOnce(common.PushLogsAndEvents, "hash", func() error {
			return expectedErr
		})
		require.Equal(t, expectedErr, err)
		require.False(t, locker.HasKey("hash"))
		require.False(t, locker.HasKey("eventlock_hash"))

		numCalls := 0
		err = eventsHandler.ProcessEventOnce(common.PushLogsAndEvents, "hash", func() error {
			numCalls++
			return nil
		})
		require.Nil(t, err)
		require.Equal(t, 1, numCalls)
		require.True(t, locker.HasKey("hash"))
	})

	t.Run("event being processed by another request should return error", func(t *testing.T) {
		t.Parallel()

		locker := mocks.NewLockerMock()
		_, _ = locker.TryLock(context.Background(), "eventlock_finalized_hash")
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = locker

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.ProcessEventOnce(common.FinalizedBlockEvents, "hash", func() error {
			require.Fail(t, "should not process")
			return nil
		})
		require.True(t, errors.Is(err, process.ErrEventInProgress))
		require.True(t, locker.HasKey("eventlock_finalized_hash"))
	})
}

func TestHandlePushEvents(t *testing.T) {
	t.Parallel()

	t.Run("empty hash should return error", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		events := data.BlockEvents{
			Hash:      "",
			ShardID:   1,
			TimeStamp: 1234,
			Events:    []data.Event{},
		}

		err = eventsHandler.HandlePushEvents(events)
		require.Equal(t, common.ErrReceivedEmptyEvents, err)
	})

	t.Run("broadcast event was called", func(t *testing.T) {
		t.Parallel()

		events := data.BlockEvents{
			Hash:      "hash1",
			ShardID:   1,
			TimeStamp: 1234,
			Events:    []data.Event{},
		}

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastCalled: func(evs data.BlockEvents) {
				require.Equal(t, events, evs)
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandlePushEvents(events)
		require.Nil(t, err)
		require.True(t, wasCalled)
	})
}

func TestHandleRevertEvents(t *testing.T) {
	t.Parallel()

	t.Run("broadcast event was called", func(t *testing.T) {
		t.Parallel()

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastRevertCalled: func(events data.RevertBlock) {
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		events := data.RevertBlock{
			Hash:  "hash1",
			Nonce: 1,
		}

		eventsHandler.HandleRevertEvents(events)
		require.True(t, wasCalled)
	})

	t.Run("check duplicates enabled, should not process event", func(t *testing.T) {
		t.Parallel()

		revertEvents := data.RevertBlock{
			Hash:  "hash1",
			Nonce: 1,
		}

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Publisher = &mocks.PublisherStub{
			BroadcastRevertCalled: func(events data.RevertBlock) {
				require.Equal(t, revertEvents, events)
				wasCalled = true
			},
		}
		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return true, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		eventsHandler.HandleRevertEvents(revertEvents)
		require.False(t, wasCalled)
	})
}

func TestHandleFinalizedEvents(t *testing.T) {
	t.Parallel()

	t.Run("broadcast finalized event was called", func(t *testing.T) {
		t.Parallel()

		finalizedEvents := data.FinalizedBlock{
			Hash: "hash1",
		}

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastFinalizedCalled: func(events data.FinalizedBlock) {
				require.Equal(t, finalizedEvents, events)
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		eventsHandler.HandleFinalizedEvents(finalizedEvents)
		require.True(t, wasCalled)
	})

	t.Run("check duplicates enabled, should not process event", func(t *testing.T) {
		t.Parallel()

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Publisher = &mocks.PublisherStub{
			BroadcastFinalizedCalled: func(events data.FinalizedBlock) {
				wasCalled = true
			},
		}
		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return true, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		events := data.FinalizedBlock{
			Hash: "hash1",
		}

		eventsHandler.HandleFinalizedEvents(events)
		require.False(t, wasCalled)
	})
}

func TestHandleTxsEvents(t *testing.T) {
	t.Parallel()

	t.Run("broadcast txs event was called", func(t *testing.T) {
		t.Parallel()

		blockTxs := data.BlockTxs{
			Hash: "hash1",
			Txs: map[string]*transaction.Transaction{
				"hash1": {
					Nonce: 1,
				},
			},
		}

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastTxsCalled: func(event data.BlockTxs) {
				require.Equal(t, blockTxs, event)
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		eventsHandler.HandleBlockTxs(blockTxs)
		require.True(t, wasCalled)
	})
}

func TestHandleScrsEvents(t *testing.T) {
	t.Parallel()

	t.Run("broadcast scrs event was called", func(t *testing.T) {
		t.Parallel()

		blockScrs := data.BlockScrs{
			Hash: "hash1",
			Scrs: map[string]*smartContractResult.SmartContractResult{
				"hash2": {
					Nonce: 2,
				},
			},
		}

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastScrsCalled: func(event data.BlockScrs) {
				require.Equal(t, blockScrs, event)
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		eventsHandler.HandleBlockScrs(blockScrs)
		require.True(t, wasCalled)
	})
}

func TestHandleBlockEventsWithOrderEvents(t *testing.T) {
	t.Parallel()

	events := data.BlockEventsWithOrder{
		Hash: "hash1",
		Txs: map[string]*outport.TxInfo{
			"hash1": {
				Transaction: &transaction.Transaction{
					Nonce: 1,
				},
				ExecutionOrder: 2,
			},
		},
	}

	t.Run("broadcast block events with order event was called", func(t *testing.T) {
		t.Parallel()

		wasCalled := false
		args := createMockEventsHandlerArgs()
		args.Publisher = &mocks.PublisherStub{
			BroadcastBlockEventsWithOrderCalled: func(event data.BlockEventsWithOrder) {
				require.Equal(t, events, events)
				wasCalled = true
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		eventsHandler.HandleBlockEventsWithOrder(events)
		require.True(t, wasCalled)
	})
}

func TestWasEventProcessedWithRetry(t *testing.T) {
	t.Parallel()

	hash := "hash1"
	prefix := "prefix_"

	t.Run("event is NOT already processed", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return false, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		ok := eventsHandler.WasEventProcessedWithRetry(prefix, hash)
		require.False(t, ok)
	})

	t.Run("event is already processed", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				return true, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		ok := eventsHandler.WasEventProcessedWithRetry(prefix, hash)
		require.True(t, ok)
	})

	t.Run("locker service is failing on first try, has no connection, works on second try", func(t *testing.T) {
		t.Parallel()

		numCallsHasConnection := 0
		numCallsIsProcessed := 0

		args := createMockEventsHandlerArgs()
		args.Locker = &mocks.LockerStub{
			WasEventProcessedCalled: func(ctx context.Context, key string) (bool, error) {
				if numCallsIsProcessed > 0 {
					return true, nil
				}
				numCallsIsProcessed++
				return false, errors.New("fail to process")
			},
			HasConnectionCalled: func(ctx context.Context) bool {
				if numCallsHasConnection > 0 {
					return true
				}
				numCallsHasConnection++
				return false
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		ok := eventsHandler.WasEventProcessedWithRetry(prefix, hash)
		require.True(t, ok)
	})
}

type publisherStubWithError struct {
	mocks.PublisherStub
	err error
}

func (ps *publisherStubWithError) BroadcastTxs(_ data.BlockTxs) error {
	return ps.err
}

func (ps *publisherStubWithError) BroadcastRevert(_ data.RevertBlock) error {
	return ps.err
}

func TestHandleEvents_PublishFailureShouldNotSetProcessedMarker(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("publish failed")

	t.Run("save block events", func(t *testing.T) {
		t.Parallel()

		headerHash := []byte("headerHash")
		markerKey := hex.EncodeToString(headerHash)
		locker := mocks.NewLockerMock()
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Publisher = &publisherStubWithError{err: expectedErr}
		args.Locker = locker
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{
					Hash:   "hash",
					Header: &block.HeaderV2{Header: &block.Header{}},
				}, nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			HeaderHash: headerHash,
			Header:     &block.HeaderV2{Header: &block.Header{}},
		})
		require.Equal(t, expectedErr, err)
		require.False(t, locker.HasKey(markerKey))
		require.False(t, locker.HasKey("eventlock_"+markerKey))
	})

	t.Run("revert events", func(t *testing.T) {
		t.Parallel()

		locker := mocks.NewLockerMock()
		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Publisher = &publisherStubWithError{err: expectedErr}
		args.Locker = locker

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleRevertEvents(data.RevertBlock{Hash: "hash1"})
		require.Equal(t, expectedErr, err)
		require.False(t, locker.HasKey("revert_hash1"))
		require.False(t, locker.HasKey("eventlock_revert_hash1"))
	})
}

func TestHandleSaveBlockEvents_CheckFailureShouldNotPublishAnything(t *testing.T) {
	t.Parallel()

	numPublished := 0
	countPublish := func() { numPublished++ }
	var checkedMessages data.SaveBlockMessages

	args := createMockEventsHandlerArgs()
	args.Publisher = &mocks.PublisherStub{
		CheckSaveBlockMessagesCalled: func(messages data.SaveBlockMessages) error {
			checkedMessages = messages
			return common.ErrPayloadTooLarge
		},
		BroadcastCalled:                     func(_ data.BlockEvents) { countPublish() },
		BroadcastTxsCalled:                  func(_ data.BlockTxs) { countPublish() },
		BroadcastScrsCalled:                 func(_ data.BlockScrs) { countPublish() },
		BroadcastBlockEventsWithOrderCalled: func(_ data.BlockEventsWithOrder) { countPublish() },
		BroadcastStateAccessesCalled:        func(_ data.BlockStateAccesses) { countPublish() },
	}
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
			return &data.InterceptorBlockData{
				Hash:   "hash",
				Header: &block.HeaderV2{Header: &block.Header{Nonce: 7}},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
		HeaderHash: []byte("headerHash"),
		Header:     &block.HeaderV2{Header: &block.Header{}},
	})
	require.Equal(t, common.ErrPayloadTooLarge, err)
	require.Equal(t, 0, numPublished)
	require.Equal(t, "hash", checkedMessages.Events.Hash)
	require.Equal(t, "hash", checkedMessages.EventsWithOrder.Hash)
	require.Equal(t, uint64(7), checkedMessages.StateAccesses.Nonce)
}

type publisherStubWithBroadcastFunc struct {
	mocks.PublisherStub
	broadcastFunc func(events data.BlockEvents) error
}

func (ps *publisherStubWithBroadcastFunc) Broadcast(events data.BlockEvents) error {
	return ps.broadcastFunc(events)
}

func TestHandleEvents_EventLockReleaseShouldRetryUntilItSucceeds(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("publish failed")
	headerHash := []byte("headerHash")
	markerKey := hex.EncodeToString(headerHash)
	lockKey := "eventlock_" + markerKey

	locker := mocks.NewLockerMock()
	locker.FailNextUnlocks(lockKey, 2)

	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.Publisher = &publisherStubWithError{err: expectedErr}
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
			return &data.InterceptorBlockData{
				Hash:   "hash",
				Header: &block.HeaderV2{Header: &block.Header{}},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     &block.HeaderV2{Header: &block.Header{}},
	})
	require.Equal(t, expectedErr, err)
	require.Equal(t, 3, locker.NumUnlockCalls(lockKey))
	require.False(t, locker.HasKey(lockKey))
	require.False(t, locker.HasKey(markerKey))
}

func TestHandleSaveBlockEventsV3_FailedEventLockReleaseShouldNotLoseExecutionResults(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("publish failed")
	header := &block.HeaderV3{ShardID: 2}
	headerHash := []byte("proposedHeaderHash")
	batchLockKey := "v3batchlock_" + hex.EncodeToString(headerHash)

	// the publish of the second execution result fails once, and so does the first attempt to
	// release its event lock
	locker := mocks.NewLockerMock()
	locker.FailNextUnlocks("eventlock_execHash2", 1)

	publishedHashes := make([]string, 0)
	failedOnce := false
	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.Publisher = &publisherStubWithBroadcastFunc{
		broadcastFunc: func(events data.BlockEvents) error {
			publishedHashes = append(publishedHashes, events.Hash)
			if events.Hash == "execHash2" && !failedOnce {
				failedOnce = true
				return expectedErr
			}

			return nil
		},
	}
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			return []*data.InterceptorBlockData{
				{Hash: "execHash1", Header: header, Nonce: 1},
				{Hash: "execHash2", Header: header, Nonce: 2},
				{Hash: "execHash3", Header: header, Nonce: 3},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     header,
	}

	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Equal(t, expectedErr, err)
	require.Equal(t, []string{"execHash1", "execHash2"}, publishedHashes)
	require.Equal(t, 2, locker.NumUnlockCalls("eventlock_execHash2"))
	require.False(t, locker.HasKey("eventlock_execHash2"))
	require.False(t, locker.HasKey("execHash2"))
	require.True(t, locker.HasKey("execHash1"))
	require.False(t, locker.HasKey(batchLockKey))

	// the retry skips the published result, and publishes the failed one and the one after it
	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.Equal(t, []string{"execHash1", "execHash2", "execHash2", "execHash3"}, publishedHashes)
}

func TestHandleSaveBlockEventsV3_FailedBatchLockReleaseShouldRetryUntilItSucceeds(t *testing.T) {
	t.Parallel()

	header := &block.HeaderV3{ShardID: 2}
	headerHash := []byte("proposedHeaderHash")
	batchLockKey := "v3batchlock_" + hex.EncodeToString(headerHash)

	locker := mocks.NewLockerMock()
	locker.FailNextUnlocks(batchLockKey, 2)

	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			return []*data.InterceptorBlockData{
				{Hash: "execHash1", Header: header, Nonce: 1},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     header,
	})
	require.Nil(t, err)
	require.Equal(t, 3, locker.NumUnlockCalls(batchLockKey))
	require.False(t, locker.HasKey(batchLockKey))
}

func TestHandleSaveBlockEventsV3_FailedCheckShouldNotPublishAnyResult(t *testing.T) {
	t.Parallel()

	expectedErr := errors.New("message too large")
	header := &block.HeaderV3{ShardID: 2}
	headerHash := []byte("proposedHeaderHash")
	batchLockKey := "v3batchlock_" + hex.EncodeToString(headerHash)
	blockData := data.ArgsSaveBlockData{HeaderHash: headerHash, Header: header}

	locker := mocks.NewLockerMock()
	publishedHashes := make([]string, 0)
	checkedHashes := make([]string, 0)
	tooLarge := "execHash2"

	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.Publisher = &mocks.PublisherStub{
		BroadcastCalled: func(events data.BlockEvents) {
			publishedHashes = append(publishedHashes, events.Hash)
		},
		CheckSaveBlockMessagesCalled: func(messages data.SaveBlockMessages) error {
			checkedHashes = append(checkedHashes, messages.Events.Hash)
			if messages.Events.Hash == tooLarge {
				return expectedErr
			}

			return nil
		},
	}
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			return []*data.InterceptorBlockData{
				{Hash: "execHash1", Header: header, Nonce: 1},
				{Hash: "execHash2", Header: header, Nonce: 2},
				{Hash: "execHash3", Header: header, Nonce: 3},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	// the second result fails its check: the first one is not published, on any retry
	for i := 0; i < 3; i++ {
		err = eventsHandler.HandleSaveBlockEvents(blockData)
		require.Equal(t, expectedErr, err)
		require.Empty(t, publishedHashes)
		require.False(t, locker.HasKey("execHash1"))
		require.False(t, locker.HasKey(batchLockKey))
	}
	require.Equal(t, []string{"execHash1", "execHash2", "execHash1", "execHash2", "execHash1", "execHash2"}, checkedHashes)

	// once the result fits, the whole delivery is published, in order
	tooLarge = ""
	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.Equal(t, []string{"execHash1", "execHash2", "execHash3"}, publishedHashes)
}

// lockerWithBlockingUnlock is a LockerMock whose first Unlock blocks until released, as an unlock
// that keeps failing while Redis is unreachable would
type lockerWithBlockingUnlock struct {
	*mocks.LockerMock
	unlockStarted chan struct{}
	releaseUnlock chan struct{}
	once          sync.Once
}

func (l *lockerWithBlockingUnlock) Unlock(ctx context.Context, key string) error {
	l.once.Do(func() {
		close(l.unlockStarted)
		<-l.releaseUnlock
	})

	return l.LockerMock.Unlock(ctx, key)
}

func TestHandleSaveBlockEvents_RetryDuringLockReleaseShouldNotBeSkipped(t *testing.T) {
	t.Parallel()

	headerHash := []byte("headerHash")
	markerKey := hex.EncodeToString(headerHash)
	expectedErr := errors.New("publish failed")

	locker := &lockerWithBlockingUnlock{
		LockerMock:    mocks.NewLockerMock(),
		unlockStarted: make(chan struct{}),
		releaseUnlock: make(chan struct{}),
	}

	var mut sync.Mutex
	numPublished := 0
	shouldFail := true
	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.Publisher = &publisherStubWithBroadcastFunc{
		broadcastFunc: func(events data.BlockEvents) error {
			mut.Lock()
			defer mut.Unlock()

			if shouldFail {
				shouldFail = false
				return expectedErr
			}
			numPublished++
			return nil
		},
	}
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
			return &data.InterceptorBlockData{
				Hash:   "hash",
				Header: &block.HeaderV2{Header: &block.Header{}},
			}, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	blockData := data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     &block.HeaderV2{Header: &block.Header{}},
	}

	// the first request fails to publish, and is stuck releasing its lock
	firstErr := make(chan error)
	go func() {
		firstErr <- eventsHandler.HandleSaveBlockEvents(blockData)
	}()
	<-locker.unlockStarted

	// the retry arrives meanwhile: it must not be answered as a duplicate
	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.True(t, errors.Is(err, process.ErrEventInProgress))

	close(locker.releaseUnlock)
	require.Equal(t, expectedErr, <-firstErr)
	require.False(t, locker.HasKey(markerKey))

	// the next retry publishes the block, and the one after it is skipped as a duplicate
	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.True(t, locker.HasKey(markerKey))
	err = eventsHandler.HandleSaveBlockEvents(blockData)
	require.Nil(t, err)
	require.Equal(t, 1, numPublished)
}

func TestHandleSaveBlockEventsV3_BatchBeingProcessedShouldReturnError(t *testing.T) {
	t.Parallel()

	headerHash := []byte("proposedHeaderHash")
	batchLockKey := "v3batchlock_" + hex.EncodeToString(headerHash)

	locker := mocks.NewLockerMock()
	_, _ = locker.TryLock(context.Background(), batchLockKey)

	args := createMockEventsHandlerArgs()
	args.CheckDuplicates = true
	args.Locker = locker
	args.EventsInterceptor = &mocks.EventsInterceptorStub{
		ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
			require.Fail(t, "should not process a batch that is being processed")
			return nil, nil
		},
	}

	eventsHandler, err := process.NewEventsHandler(args)
	require.Nil(t, err)

	err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
		HeaderHash: headerHash,
		Header:     &block.HeaderV3{},
	})
	require.True(t, errors.Is(err, process.ErrEventInProgress))
	require.True(t, locker.HasKey(batchLockKey))
}

func TestHandleSaveBlockEvents_BlockData(t *testing.T) {
	t.Parallel()

	t.Run("no block data preparer, should not publish block data", func(t *testing.T) {
		t.Parallel()

		args := createMockEventsHandlerArgs()
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{Hash: "hash", Header: eventsData.Header}, nil
			},
		}
		args.Publisher = &mocks.PublisherStub{
			CheckSaveBlockMessagesCalled: func(messages data.SaveBlockMessages) error {
				assert.Nil(t, messages.BlockData)
				return nil
			},
			BroadcastBlockDataCalled: func(blockData data.BlockData) error {
				assert.Fail(t, "should have not been called")
				return nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			HeaderHash: []byte("hash"),
			Header:     &block.Header{},
		})
		require.Nil(t, err)
	})

	t.Run("before header v3, should check and publish the block data of the header, after the other messages", func(t *testing.T) {
		t.Parallel()

		headerHash := []byte("hash")
		expectedBlockData := &data.BlockData{BlockHash: hex.EncodeToString(headerHash)}

		args := createMockEventsHandlerArgs()
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{Hash: hex.EncodeToString(headerHash), Header: eventsData.Header}, nil
			},
		}
		args.BlockDataPreparer = &mocks.BlockDataPreparerStub{
			PrepareBlockDataCalled: func(saveBlockData *data.ArgsSaveBlockData) map[string]*data.BlockData {
				assert.Equal(t, headerHash, saveBlockData.HeaderHash)
				return map[string]*data.BlockData{expectedBlockData.BlockHash: expectedBlockData}
			},
		}

		published := make([]string, 0)
		args.Publisher = &mocks.PublisherStub{
			CheckSaveBlockMessagesCalled: func(messages data.SaveBlockMessages) error {
				assert.Equal(t, expectedBlockData, messages.BlockData)
				published = append(published, "check")
				return nil
			},
			BroadcastStateAccessesCalled: func(event data.BlockStateAccesses) {
				published = append(published, common.BlockStateAccesses)
			},
			BroadcastBlockDataCalled: func(blockData data.BlockData) error {
				assert.Equal(t, *expectedBlockData, blockData)
				published = append(published, common.BlockData)
				return nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			HeaderHash: headerHash,
			Header:     &block.Header{},
		})
		require.Nil(t, err)
		assert.Equal(t, []string{"check", common.BlockStateAccesses, common.BlockData}, published)
	})

	t.Run("header v3, should publish the block data of every execution result", func(t *testing.T) {
		t.Parallel()

		blocksData := map[string]*data.BlockData{
			"result1": {BlockHash: "result1"},
			"result2": {BlockHash: "result2"},
		}

		args := createMockEventsHandlerArgs()
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsV3Called: func(eventsData *data.ArgsSaveBlockData) ([]*data.InterceptorBlockData, error) {
				return []*data.InterceptorBlockData{
					{Hash: "result1", Header: eventsData.Header},
					{Hash: "result2", Header: eventsData.Header},
				}, nil
			},
		}
		args.BlockDataPreparer = &mocks.BlockDataPreparerStub{
			PrepareBlockDataCalled: func(saveBlockData *data.ArgsSaveBlockData) map[string]*data.BlockData {
				return blocksData
			},
		}

		checked := make([]string, 0)
		published := make([]string, 0)
		args.Publisher = &mocks.PublisherStub{
			CheckSaveBlockMessagesCalled: func(messages data.SaveBlockMessages) error {
				require.NotNil(t, messages.BlockData)
				assert.Equal(t, messages.Events.Hash, messages.BlockData.BlockHash)
				checked = append(checked, messages.BlockData.BlockHash)
				return nil
			},
			BroadcastBlockDataCalled: func(blockData data.BlockData) error {
				published = append(published, blockData.BlockHash)
				return nil
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			HeaderHash: []byte("proposed"),
			Header:     &block.HeaderV3{},
		})
		require.Nil(t, err)
		assert.Equal(t, []string{"result1", "result2"}, checked)
		assert.Equal(t, []string{"result1", "result2"}, published)
	})

	t.Run("block data publish failure should return error and not set the processed marker", func(t *testing.T) {
		t.Parallel()

		expectedErr := errors.New("block data publish error")
		markerWasSet := false

		args := createMockEventsHandlerArgs()
		args.CheckDuplicates = true
		args.Locker = &mocks.LockerStub{
			TryLockCalled: func(ctx context.Context, key string) (bool, error) {
				return true, nil
			},
			MarkEventProcessedCalled: func(ctx context.Context, key string) error {
				markerWasSet = true
				return nil
			},
		}
		args.EventsInterceptor = &mocks.EventsInterceptorStub{
			ProcessBlockEventsCalled: func(eventsData *data.ArgsSaveBlockData) (*data.InterceptorBlockData, error) {
				return &data.InterceptorBlockData{Hash: "68617368", Header: eventsData.Header}, nil
			},
		}
		args.BlockDataPreparer = &mocks.BlockDataPreparerStub{
			PrepareBlockDataCalled: func(saveBlockData *data.ArgsSaveBlockData) map[string]*data.BlockData {
				return map[string]*data.BlockData{"68617368": {BlockHash: "68617368"}}
			},
		}
		args.Publisher = &mocks.PublisherStub{
			BroadcastBlockDataCalled: func(blockData data.BlockData) error {
				return expectedErr
			},
		}

		eventsHandler, err := process.NewEventsHandler(args)
		require.Nil(t, err)

		err = eventsHandler.HandleSaveBlockEvents(data.ArgsSaveBlockData{
			HeaderHash: []byte("hash"),
			Header:     &block.Header{},
		})
		require.Equal(t, expectedErr, err)
		assert.False(t, markerWasSet)
	})
}
