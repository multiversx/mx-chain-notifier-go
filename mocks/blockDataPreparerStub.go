package mocks

import "github.com/multiversx/mx-chain-notifier-go/data"

// BlockDataPreparerStub -
type BlockDataPreparerStub struct {
	PrepareBlockDataCalled func(args *data.ArgsSaveBlockData) map[string]*data.BlockData
}

// PrepareBlockData -
func (stub *BlockDataPreparerStub) PrepareBlockData(args *data.ArgsSaveBlockData) map[string]*data.BlockData {
	if stub.PrepareBlockDataCalled != nil {
		return stub.PrepareBlockDataCalled(args)
	}

	return nil
}

// IsInterfaceNil -
func (stub *BlockDataPreparerStub) IsInterfaceNil() bool {
	return stub == nil
}
