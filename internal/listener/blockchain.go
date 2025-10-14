package listener

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"strings"
	"time"

	"blockchain-indexer/config"
	"blockchain-indexer/internal/db"
	"blockchain-indexer/internal/models"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

// PetDIDRegistry ABI for ControllerChanged event
const petDIDRegistryABI = `[
	{
		"anonymous": false,
		"inputs": [
			{"indexed": true, "name": "petDID", "type": "string"},
			{"indexed": true, "name": "oldController", "type": "address"},
			{"indexed": true, "name": "newController", "type": "address"}
		],
		"name": "ControllerChanged",
		"type": "event"
	}
]`

type BlockchainListener struct {
	client      *ethclient.Client
	db          *db.PostgresDB
	cfg         *config.Config
	contractABI abi.ABI
	ctx         context.Context
	cancel      context.CancelFunc
}

func NewBlockchainListener(cfg *config.Config, database *db.PostgresDB) (*BlockchainListener, error) {
	client, err := ethclient.Dial(cfg.RPCUrl)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to blockchain: %w", err)
	}

	contractABI, err := abi.JSON(strings.NewReader(petDIDRegistryABI))
	if err != nil {
		return nil, fmt.Errorf("failed to parse contract ABI: %w", err)
	}

	ctx, cancel := context.WithCancel(context.Background())

	return &BlockchainListener{
		client:      client,
		db:          database,
		cfg:         cfg,
		contractABI: contractABI,
		ctx:         ctx,
		cancel:      cancel,
	}, nil
}

func (bl *BlockchainListener) Close() {
	bl.cancel()
	if bl.client != nil {
		bl.client.Close()
	}
}

func (bl *BlockchainListener) IsConnected() bool {
	if bl.client == nil {
		return false
	}
	_, err := bl.client.BlockNumber(context.Background())
	return err == nil
}

// Start begins listening for blockchain events
func (bl *BlockchainListener) Start() error {
	log.Println("Starting blockchain listener...")

	// First, perform historical sync
	if err := bl.syncHistoricalEvents(); err != nil {
		log.Printf("Warning: historical sync failed: %v", err)
	}

	// Then start real-time listening
	go bl.listenForNewEvents()

	log.Println("Blockchain listener started successfully")
	return nil
}

// syncHistoricalEvents syncs past events from the blockchain
func (bl *BlockchainListener) syncHistoricalEvents() error {
	log.Println("Starting historical event sync...")

	lastIndexedBlock, err := bl.db.GetLastIndexedBlock()
	if err != nil {
		return fmt.Errorf("failed to get last indexed block: %w", err)
	}

	// If this is the first sync, start from configured start block
	if lastIndexedBlock == 0 {
		lastIndexedBlock = bl.cfg.StartBlock
	}

	currentBlock, err := bl.client.BlockNumber(bl.ctx)
	if err != nil {
		return fmt.Errorf("failed to get current block number: %w", err)
	}

	if lastIndexedBlock >= int64(currentBlock) {
		log.Printf("Already synced up to block %d (current: %d)", lastIndexedBlock, currentBlock)
		return nil
	}

	log.Printf("Syncing from block %d to %d...", lastIndexedBlock+1, currentBlock)

	// Mark as syncing
	if err := bl.db.UpdateIndexerStatus(lastIndexedBlock, true); err != nil {
		return fmt.Errorf("failed to update indexer status: %w", err)
	}

	// Sync in chunks to avoid RPC range limits
	chunkSize := int64(1000)
	contractAddress := common.HexToAddress(bl.cfg.PetDIDRegistryAddr)

	for fromBlock := lastIndexedBlock + 1; fromBlock <= int64(currentBlock); fromBlock += chunkSize {
		toBlock := fromBlock + chunkSize - 1
		if toBlock > int64(currentBlock) {
			toBlock = int64(currentBlock)
		}

		log.Printf("Syncing blocks %d to %d...", fromBlock, toBlock)

		query := ethereum.FilterQuery{
			FromBlock: big.NewInt(fromBlock),
			ToBlock:   big.NewInt(toBlock),
			Addresses: []common.Address{contractAddress},
			Topics:    [][]common.Hash{{bl.contractABI.Events["ControllerChanged"].ID}},
		}

		logs, err := bl.client.FilterLogs(bl.ctx, query)
		if err != nil {
			log.Printf("Error fetching logs for blocks %d-%d: %v", fromBlock, toBlock, err)
			continue
		}

		log.Printf("Found %d events in blocks %d-%d", len(logs), fromBlock, toBlock)

		for _, vLog := range logs {
			if err := bl.processLog(vLog); err != nil {
				log.Printf("Error processing log: %v", err)
			}
		}

		// Update last indexed block after each chunk
		if err := bl.db.UpdateIndexerStatus(toBlock, true); err != nil {
			log.Printf("Error updating indexer status: %v", err)
		}
	}

	// Mark syncing as complete
	if err := bl.db.UpdateIndexerStatus(int64(currentBlock), false); err != nil {
		return fmt.Errorf("failed to update indexer status: %w", err)
	}

	log.Printf("Historical sync completed. Synced up to block %d", currentBlock)
	return nil
}

// listenForNewEvents subscribes to new events in real-time
func (bl *BlockchainListener) listenForNewEvents() {
	log.Println("Starting real-time event listener...")

	contractAddress := common.HexToAddress(bl.cfg.PetDIDRegistryAddr)

	query := ethereum.FilterQuery{
		Addresses: []common.Address{contractAddress},
		Topics:    [][]common.Hash{{bl.contractABI.Events["ControllerChanged"].ID}},
	}

	logs := make(chan types.Log)
	sub, err := bl.client.SubscribeFilterLogs(bl.ctx, query, logs)
	if err != nil {
		log.Printf("Failed to subscribe to logs, falling back to polling: %v", err)
		bl.pollForNewEvents()
		return
	}
	defer sub.Unsubscribe()

	for {
		select {
		case <-bl.ctx.Done():
			log.Println("Stopping real-time event listener...")
			return
		case err := <-sub.Err():
			log.Printf("Subscription error: %v, restarting...", err)
			time.Sleep(5 * time.Second)
			bl.listenForNewEvents()
			return
		case vLog := <-logs:
			if err := bl.processLog(vLog); err != nil {
				log.Printf("Error processing log: %v", err)
			}
		}
	}
}

// pollForNewEvents polls for new events (fallback for WebSocket failures)
func (bl *BlockchainListener) pollForNewEvents() {
	log.Println("Starting polling mode for new events...")

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	contractAddress := common.HexToAddress(bl.cfg.PetDIDRegistryAddr)

	for {
		select {
		case <-bl.ctx.Done():
			return
		case <-ticker.C:
			lastIndexedBlock, err := bl.db.GetLastIndexedBlock()
			if err != nil {
				log.Printf("Error getting last indexed block: %v", err)
				continue
			}

			currentBlock, err := bl.client.BlockNumber(bl.ctx)
			if err != nil {
				log.Printf("Error getting current block: %v", err)
				continue
			}

			if lastIndexedBlock >= int64(currentBlock) {
				continue
			}

			query := ethereum.FilterQuery{
				FromBlock: big.NewInt(lastIndexedBlock + 1),
				ToBlock:   big.NewInt(int64(currentBlock)),
				Addresses: []common.Address{contractAddress},
				Topics:    [][]common.Hash{{bl.contractABI.Events["ControllerChanged"].ID}},
			}

			logs, err := bl.client.FilterLogs(bl.ctx, query)
			if err != nil {
				log.Printf("Error fetching logs: %v", err)
				continue
			}

			for _, vLog := range logs {
				if err := bl.processLog(vLog); err != nil {
					log.Printf("Error processing log: %v", err)
				}
			}

			if len(logs) > 0 {
				if err := bl.db.UpdateIndexerStatus(int64(currentBlock), false); err != nil {
					log.Printf("Error updating indexer status: %v", err)
				}
			}
		}
	}
}

// processLog processes a single ControllerChanged log
func (bl *BlockchainListener) processLog(vLog types.Log) error {
	// All parameters are indexed, so read from topics
	// topic[0] = event signature
	// topic[1] = petDID (hashed)
	// topic[2] = oldController
	// topic[3] = newController

	if len(vLog.Topics) < 4 {
		return fmt.Errorf("insufficient topics in log (expected 4, got %d)", len(vLog.Topics))
	}

	// Extract indexed address parameters from topics
	oldController := common.BytesToAddress(vLog.Topics[2].Bytes())
	newController := common.BytesToAddress(vLog.Topics[3].Bytes())

	// For indexed string (petDID), we need to get the actual string from transaction input
	// Get the transaction to extract petDID from input data
	tx, _, err := bl.client.TransactionByHash(bl.ctx, vLog.TxHash)
	if err != nil {
		return fmt.Errorf("failed to get transaction: %w", err)
	}

	// Parse the transaction input to get the petDID
	method, err := bl.contractABI.MethodById(tx.Data()[:4])
	if err != nil {
		return fmt.Errorf("failed to get method: %w", err)
	}

	// Unpack the input data to get parameters
	inputs, err := method.Inputs.Unpack(tx.Data()[4:])
	if err != nil {
		return fmt.Errorf("failed to unpack input data: %w", err)
	}

	// First parameter should be petDID (string)
	petDID, ok := inputs[0].(string)
	if !ok {
		return fmt.Errorf("failed to extract petDID from transaction input")
	}

	// Get block timestamp
	block, err := bl.client.BlockByNumber(bl.ctx, big.NewInt(int64(vLog.BlockNumber)))
	if err != nil {
		return fmt.Errorf("failed to get block: %w", err)
	}

	// Count existing transfers for this pet to determine transfer index
	existingTransfers, _, err := bl.db.GetPetTransferHistory(petDID, 1000000, 0)
	if err != nil {
		log.Printf("Warning: failed to get existing transfers: %v", err)
	}
	transferIndex := int32(len(existingTransfers))

	// Create transfer event
	transferEvent := &models.TransferEvent{
		PetDID:             petDID,
		PreviousController: strings.ToLower(oldController.Hex()),
		NewController:      strings.ToLower(newController.Hex()),
		BlockNumber:        int64(vLog.BlockNumber),
		TransactionHash:    vLog.TxHash.Hex(),
		Timestamp:          int64(block.Time()),
		TransferIndex:      transferIndex,
	}

	// Insert into database
	if err := bl.db.InsertTransferEvent(transferEvent); err != nil {
		return fmt.Errorf("failed to insert transfer event: %w", err)
	}

	log.Printf("Processed transfer: PetDID=%s, From=%s, To=%s, Block=%d",
		petDID,
		oldController.Hex(),
		newController.Hex(),
		vLog.BlockNumber,
	)

	return nil
}

// GetCurrentBlockNumber returns the current blockchain block number
func (bl *BlockchainListener) GetCurrentBlockNumber() (uint64, error) {
	return bl.client.BlockNumber(bl.ctx)
}
