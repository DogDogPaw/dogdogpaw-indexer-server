# Blockchain Indexer Service

A high-performance Golang microservice that indexes pet transfer events from the Hyperledger Besu blockchain and provides gRPC API for querying transfer history.

## Features

- **Real-time Event Listening**: Subscribes to `ControllerChanged` events from PetDIDRegistry smart contract
- **Historical Sync**: Syncs past events in chunks to avoid RPC range limits
- **PostgreSQL Storage**: Efficient storage and querying of transfer history
- **gRPC API**: Fast inter-service communication with api-gateway
- **Health Checks**: Kubernetes-ready health check endpoints
- **Minimal Resources**: Optimized for ~10m CPU, 32Mi RAM usage

## Architecture

```
blockchain-indexer/
├── cmd/indexer/           # Application entry point
├── internal/
│   ├── listener/          # Blockchain event listener
│   ├── grpc/              # gRPC server implementation
│   ├── db/                # PostgreSQL database layer
│   └── models/            # Data models
├── proto/                 # Protobuf definitions
├── config/                # Configuration management
└── Dockerfile             # Container image
```

## Prerequisites

- Go 1.21+
- PostgreSQL 13+
- Protocol Buffers compiler (protoc)
- Access to Hyperledger Besu RPC endpoint

## Installation

1. **Clone and setup**:
```bash
cd blockchain-indexer
cp .env.example .env
# Edit .env with your configuration
```

2. **Install dependencies**:
```bash
make deps
```

3. **Generate protobuf code**:
```bash
make proto
```

4. **Build the application**:
```bash
make build
```

## Configuration

Edit `.env` file:

```env
# Server
GRPC_PORT=50052

# Blockchain
RPC_URL=http://your-besu-node:8545
PET_DID_REGISTRY_ADDRESS=0xYourContractAddress
START_BLOCK=0
CHAIN_ID=1337

# Database
DB_HOST=localhost
DB_PORT=5432
DB_USER=postgres
DB_PASSWORD=postgres
DB_NAME=blockchain_indexer
DB_SSL_MODE=disable
```

## Running

### Local Development

```bash
make run
```

### Docker

```bash
make docker-build
make docker-run
```

## gRPC API

### GetPetTransferHistory

Get complete transfer history for a specific pet.

**Request**:
```protobuf
message GetPetTransferHistoryRequest {
  string petDID = 1;
  int32 limit = 2;
  int32 offset = 3;
}
```

**Response**:
```protobuf
message GetPetTransferHistoryResponse {
  bool success = 1;
  string petDID = 2;
  int32 totalTransfers = 3;
  repeated TransferEvent history = 4;
  string error = 5;
}
```

### GetPetCurrentController

Get the current controller of a pet.

**Request**:
```protobuf
message GetPetCurrentControllerRequest {
  string petDID = 1;
}
```

### GetTransfersByController

Get all transfers involving a specific controller address.

**Request**:
```protobuf
message GetTransfersByControllerRequest {
  string controllerAddress = 1;
  int32 limit = 2;
  int32 offset = 3;
}
```

### GetIndexerStats

Get indexer synchronization statistics.

**Response**:
```protobuf
message GetIndexerStatsResponse {
  bool success = 1;
  int64 totalPetsTracked = 2;
  int64 totalTransfers = 3;
  int64 lastIndexedBlock = 4;
  int64 currentBlockNumber = 5;
  bool isSyncing = 6;
  string lastSyncTime = 7;
}
```

### HealthCheck

Kubernetes health check endpoint.

## Database Schema

### transfer_events

```sql
CREATE TABLE transfer_events (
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
```

### indexer_status

```sql
CREATE TABLE indexer_status (
  id SERIAL PRIMARY KEY,
  last_indexed_block BIGINT NOT NULL DEFAULT 0,
  is_syncing BOOLEAN NOT NULL DEFAULT false,
  last_sync_time TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
  updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);
```

## Integration with API Gateway

The api-gateway communicates with this service via gRPC. Add to api-gateway:

```typescript
// api-gateway/src/indexer/indexer.module.ts
ClientsModule.register([
  {
    name: 'INDEXER_GRPC_SERVICE',
    transport: Transport.GRPC,
    options: {
      package: 'indexer',
      protoPath: join(__dirname, '../../proto/indexer.proto'),
      url: process.env.INDEXER_SERVICE_URL || 'localhost:50052',
    },
  },
])
```

## Performance

- **CPU**: ~10m (idle) to 50m (syncing)
- **Memory**: 32-64Mi
- **Storage**: ~1KB per transfer event
- **Sync Speed**: ~5000 blocks/second

## Kubernetes Deployment

See `k8s/deployment.yaml` for Kubernetes manifest with:
- Resource limits: 50m CPU, 64Mi RAM
- Health checks and readiness probes
- Single replica (event ordering)

## Monitoring

The service logs all events:
- Event processing: `Processed transfer: PetDID=..., From=..., To=...`
- Sync progress: `Syncing blocks X to Y...`
- Health checks: Database and blockchain connectivity

## License

MIT
