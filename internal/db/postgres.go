package db

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"blockchain-indexer/config"
	"blockchain-indexer/internal/models"

	_ "github.com/lib/pq"
)

type PostgresDB struct {
	db *sql.DB
}

func NewPostgresDB(cfg *config.Config) (*PostgresDB, error) {
	connStr := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=%s",
		cfg.DBHost, cfg.DBPort, cfg.DBUser, cfg.DBPassword, cfg.DBName, cfg.DBSSLMode,
	)

	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Test connection
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("failed to ping database: %w", err)
	}

	// Set connection pool settings
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)

	log.Println("Database connection established successfully")

	return &PostgresDB{db: db}, nil
}

func (p *PostgresDB) Close() error {
	return p.db.Close()
}

func (p *PostgresDB) Ping() error {
	return p.db.Ping()
}

// InitSchema creates the necessary database tables
func (p *PostgresDB) InitSchema() error {
	schema := `
	CREATE TABLE IF NOT EXISTS transfer_events (
		id SERIAL PRIMARY KEY,
		pet_did VARCHAR(255) NOT NULL,
		previous_controller VARCHAR(255) NOT NULL,
		new_controller VARCHAR(255) NOT NULL,
		block_number BIGINT NOT NULL,
		transaction_hash VARCHAR(255) NOT NULL,
		timestamp BIGINT NOT NULL,
		transfer_index INTEGER NOT NULL,
		created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(pet_did, block_number, transaction_hash)
	);

	CREATE INDEX IF NOT EXISTS idx_pet_did ON transfer_events(pet_did);
	CREATE INDEX IF NOT EXISTS idx_new_controller ON transfer_events(new_controller);
	CREATE INDEX IF NOT EXISTS idx_previous_controller ON transfer_events(previous_controller);
	CREATE INDEX IF NOT EXISTS idx_block_number ON transfer_events(block_number);
	CREATE INDEX IF NOT EXISTS idx_timestamp ON transfer_events(timestamp);

	CREATE TABLE IF NOT EXISTS indexer_status (
		id SERIAL PRIMARY KEY,
		last_indexed_block BIGINT NOT NULL DEFAULT 0,
		is_syncing BOOLEAN NOT NULL DEFAULT false,
		last_sync_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
	);

	INSERT INTO indexer_status (id, last_indexed_block, is_syncing)
	VALUES (1, 0, false)
	ON CONFLICT (id) DO NOTHING;
	`

	_, err := p.db.Exec(schema)
	if err != nil {
		return fmt.Errorf("failed to initialize schema: %w", err)
	}

	log.Println("Database schema initialized successfully")
	return nil
}

// InsertTransferEvent inserts a new transfer event
func (p *PostgresDB) InsertTransferEvent(event *models.TransferEvent) error {
	query := `
		INSERT INTO transfer_events (
			pet_did, previous_controller, new_controller,
			block_number, transaction_hash, timestamp, transfer_index
		) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (pet_did, block_number, transaction_hash) DO NOTHING
		RETURNING id
	`

	err := p.db.QueryRow(
		query,
		event.PetDID,
		event.PreviousController,
		event.NewController,
		event.BlockNumber,
		event.TransactionHash,
		event.Timestamp,
		event.TransferIndex,
	).Scan(&event.ID)

	if err != nil && err != sql.ErrNoRows {
		return fmt.Errorf("failed to insert transfer event: %w", err)
	}

	return nil
}

// GetPetTransferHistory retrieves transfer history for a specific pet
func (p *PostgresDB) GetPetTransferHistory(petDID string, limit, offset int32) ([]models.TransferEvent, int32, error) {
	// Get total count
	var totalCount int32
	countQuery := `SELECT COUNT(*) FROM transfer_events WHERE pet_did = $1`
	err := p.db.QueryRow(countQuery, petDID).Scan(&totalCount)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get total count: %w", err)
	}

	// Get paginated results
	query := `
		SELECT id, pet_did, previous_controller, new_controller,
		       block_number, transaction_hash, timestamp, transfer_index, created_at
		FROM transfer_events
		WHERE pet_did = $1
		ORDER BY block_number ASC, transfer_index ASC
		LIMIT $2 OFFSET $3
	`

	rows, err := p.db.Query(query, petDID, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query transfer history: %w", err)
	}
	defer rows.Close()

	var events []models.TransferEvent
	for rows.Next() {
		var event models.TransferEvent
		err := rows.Scan(
			&event.ID,
			&event.PetDID,
			&event.PreviousController,
			&event.NewController,
			&event.BlockNumber,
			&event.TransactionHash,
			&event.Timestamp,
			&event.TransferIndex,
			&event.CreatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan transfer event: %w", err)
		}
		events = append(events, event)
	}

	return events, totalCount, nil
}

// GetTransfersByController retrieves all transfers involving a specific controller
func (p *PostgresDB) GetTransfersByController(controller string, limit, offset int32) ([]models.TransferEvent, int32, error) {
	// Get total count
	var totalCount int32
	countQuery := `
		SELECT COUNT(*) FROM transfer_events
		WHERE new_controller = $1 OR previous_controller = $1
	`
	err := p.db.QueryRow(countQuery, controller).Scan(&totalCount)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get total count: %w", err)
	}

	// Get paginated results
	query := `
		SELECT id, pet_did, previous_controller, new_controller,
		       block_number, transaction_hash, timestamp, transfer_index, created_at
		FROM transfer_events
		WHERE new_controller = $1 OR previous_controller = $1
		ORDER BY block_number DESC, transfer_index DESC
		LIMIT $2 OFFSET $3
	`

	rows, err := p.db.Query(query, controller, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query transfers by controller: %w", err)
	}
	defer rows.Close()

	var events []models.TransferEvent
	for rows.Next() {
		var event models.TransferEvent
		err := rows.Scan(
			&event.ID,
			&event.PetDID,
			&event.PreviousController,
			&event.NewController,
			&event.BlockNumber,
			&event.TransactionHash,
			&event.Timestamp,
			&event.TransferIndex,
			&event.CreatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan transfer event: %w", err)
		}
		events = append(events, event)
	}

	return events, totalCount, nil
}

// GetPetCurrentController retrieves the current controller for a pet
func (p *PostgresDB) GetPetCurrentController(petDID string) (*models.TransferEvent, int32, error) {
	var totalCount int32
	countQuery := `SELECT COUNT(*) FROM transfer_events WHERE pet_did = $1`
	err := p.db.QueryRow(countQuery, petDID).Scan(&totalCount)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to get total count: %w", err)
	}

	if totalCount == 0 {
		return nil, 0, nil
	}

	query := `
		SELECT id, pet_did, previous_controller, new_controller,
		       block_number, transaction_hash, timestamp, transfer_index, created_at
		FROM transfer_events
		WHERE pet_did = $1
		ORDER BY block_number DESC, transfer_index DESC
		LIMIT 1
	`

	var event models.TransferEvent
	err = p.db.QueryRow(query, petDID).Scan(
		&event.ID,
		&event.PetDID,
		&event.PreviousController,
		&event.NewController,
		&event.BlockNumber,
		&event.TransactionHash,
		&event.Timestamp,
		&event.TransferIndex,
		&event.CreatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, 0, nil
	}

	if err != nil {
		return nil, 0, fmt.Errorf("failed to get current controller: %w", err)
	}

	return &event, totalCount, nil
}

// GetIndexerStats retrieves indexer statistics
func (p *PostgresDB) GetIndexerStats() (totalPets, totalTransfers int64, status *models.IndexerStatus, err error) {
	// Get total unique pets
	err = p.db.QueryRow(`SELECT COUNT(DISTINCT pet_did) FROM transfer_events`).Scan(&totalPets)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("failed to get total pets: %w", err)
	}

	// Get total transfers
	err = p.db.QueryRow(`SELECT COUNT(*) FROM transfer_events`).Scan(&totalTransfers)
	if err != nil {
		return 0, 0, nil, fmt.Errorf("failed to get total transfers: %w", err)
	}

	// Get indexer status
	status = &models.IndexerStatus{}
	query := `
		SELECT id, last_indexed_block, is_syncing, last_sync_time, updated_at
		FROM indexer_status
		WHERE id = 1
	`
	err = p.db.QueryRow(query).Scan(
		&status.ID,
		&status.LastIndexedBlock,
		&status.IsSyncing,
		&status.LastSyncTime,
		&status.UpdatedAt,
	)

	if err != nil {
		return 0, 0, nil, fmt.Errorf("failed to get indexer status: %w", err)
	}

	return totalPets, totalTransfers, status, nil
}

// UpdateIndexerStatus updates the indexer status
func (p *PostgresDB) UpdateIndexerStatus(lastBlock int64, isSyncing bool) error {
	query := `
		UPDATE indexer_status
		SET last_indexed_block = $1, is_syncing = $2, last_sync_time = $3, updated_at = $4
		WHERE id = 1
	`

	_, err := p.db.Exec(query, lastBlock, isSyncing, time.Now(), time.Now())
	if err != nil {
		return fmt.Errorf("failed to update indexer status: %w", err)
	}

	return nil
}

// GetLastIndexedBlock retrieves the last indexed block number
func (p *PostgresDB) GetLastIndexedBlock() (int64, error) {
	var lastBlock int64
	query := `SELECT last_indexed_block FROM indexer_status WHERE id = 1`
	err := p.db.QueryRow(query).Scan(&lastBlock)
	if err != nil {
		return 0, fmt.Errorf("failed to get last indexed block: %w", err)
	}
	return lastBlock, nil
}
