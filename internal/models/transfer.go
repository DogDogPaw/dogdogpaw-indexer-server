package models

import "time"

// TransferEvent represents a pet controller transfer event
type TransferEvent struct {
	ID                 int64     `json:"id" db:"id"`
	PetDID             string    `json:"petDID" db:"pet_did"`
	PreviousController string    `json:"previousController" db:"previous_controller"`
	NewController      string    `json:"newController" db:"new_controller"`
	BlockNumber        int64     `json:"blockNumber" db:"block_number"`
	TransactionHash    string    `json:"transactionHash" db:"transaction_hash"`
	Timestamp          int64     `json:"timestamp" db:"timestamp"`
	TransferIndex      int32     `json:"transferIndex" db:"transfer_index"`
	CreatedAt          time.Time `json:"createdAt" db:"created_at"`
}

// IndexerStatus represents the current indexer synchronization status
type IndexerStatus struct {
	ID               int64     `json:"id" db:"id"`
	LastIndexedBlock int64     `json:"lastIndexedBlock" db:"last_indexed_block"`
	IsSyncing        bool      `json:"isSyncing" db:"is_syncing"`
	LastSyncTime     time.Time `json:"lastSyncTime" db:"last_sync_time"`
	UpdatedAt        time.Time `json:"updatedAt" db:"updated_at"`
}
