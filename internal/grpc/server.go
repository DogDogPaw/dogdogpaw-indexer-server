package grpc

import (
	"context"
	"fmt"
	"log"
	"net"
	"time"

	"blockchain-indexer/config"
	"blockchain-indexer/internal/db"
	"blockchain-indexer/internal/listener"
	pb "blockchain-indexer/proto"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

type IndexerServer struct {
	pb.UnimplementedIndexerServiceServer
	db       *db.PostgresDB
	listener *listener.BlockchainListener
	cfg      *config.Config
}

func NewIndexerServer(database *db.PostgresDB, blockchainListener *listener.BlockchainListener, cfg *config.Config) *IndexerServer {
	return &IndexerServer{
		db:       database,
		listener: blockchainListener,
		cfg:      cfg,
	}
}

func (s *IndexerServer) GetPetTransferHistory(ctx context.Context, req *pb.GetPetTransferHistoryRequest) (*pb.GetPetTransferHistoryResponse, error) {
	log.Printf("GetPetTransferHistory called for petDID: %s", req.PetDID)

	limit := req.Limit
	if limit <= 0 {
		limit = 100 // Default limit
	}
	if limit > 1000 {
		limit = 1000 // Max limit
	}

	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	events, totalCount, err := s.db.GetPetTransferHistory(req.PetDID, limit, offset)
	if err != nil {
		log.Printf("Error getting pet transfer history: %v", err)
		return &pb.GetPetTransferHistoryResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to get transfer history: %v", err),
		}, nil
	}

	var history []*pb.TransferEvent
	for _, event := range events {
		history = append(history, &pb.TransferEvent{
			PetDID:             event.PetDID,
			PreviousController: event.PreviousController,
			NewController:      event.NewController,
			BlockNumber:        event.BlockNumber,
			TransactionHash:    event.TransactionHash,
			Timestamp:          event.Timestamp,
			TimestampISO:       time.Unix(event.Timestamp, 0).UTC().Format(time.RFC3339),
			TransferIndex:      event.TransferIndex,
		})
	}

	return &pb.GetPetTransferHistoryResponse{
		Success:        true,
		PetDID:         req.PetDID,
		TotalTransfers: totalCount,
		History:        history,
	}, nil
}

func (s *IndexerServer) GetPetCurrentController(ctx context.Context, req *pb.GetPetCurrentControllerRequest) (*pb.GetPetCurrentControllerResponse, error) {
	log.Printf("GetPetCurrentController called for petDID: %s", req.PetDID)

	event, totalCount, err := s.db.GetPetCurrentController(req.PetDID)
	if err != nil {
		log.Printf("Error getting current controller: %v", err)
		return &pb.GetPetCurrentControllerResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to get current controller: %v", err),
		}, nil
	}

	if event == nil {
		return &pb.GetPetCurrentControllerResponse{
			Success:        true,
			PetDID:         req.PetDID,
			TotalTransfers: 0,
			Error:          "No transfer history found for this pet",
		}, nil
	}

	return &pb.GetPetCurrentControllerResponse{
		Success:                   true,
		PetDID:                    req.PetDID,
		CurrentController:         event.NewController,
		LastTransferTimestamp:     event.Timestamp,
		LastTransferTimestampISO:  time.Unix(event.Timestamp, 0).UTC().Format(time.RFC3339),
		TotalTransfers:            totalCount,
	}, nil
}

func (s *IndexerServer) GetTransfersByController(ctx context.Context, req *pb.GetTransfersByControllerRequest) (*pb.GetTransfersByControllerResponse, error) {
	log.Printf("GetTransfersByController called for controller: %s", req.ControllerAddress)

	limit := req.Limit
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}

	offset := req.Offset
	if offset < 0 {
		offset = 0
	}

	events, totalCount, err := s.db.GetTransfersByController(req.ControllerAddress, limit, offset)
	if err != nil {
		log.Printf("Error getting transfers by controller: %v", err)
		return &pb.GetTransfersByControllerResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to get transfers: %v", err),
		}, nil
	}

	var transfers []*pb.TransferEvent
	for _, event := range events {
		transfers = append(transfers, &pb.TransferEvent{
			PetDID:             event.PetDID,
			PreviousController: event.PreviousController,
			NewController:      event.NewController,
			BlockNumber:        event.BlockNumber,
			TransactionHash:    event.TransactionHash,
			Timestamp:          event.Timestamp,
			TimestampISO:       time.Unix(event.Timestamp, 0).UTC().Format(time.RFC3339),
			TransferIndex:      event.TransferIndex,
		})
	}

	return &pb.GetTransfersByControllerResponse{
		Success:           true,
		ControllerAddress: req.ControllerAddress,
		TotalTransfers:    totalCount,
		Transfers:         transfers,
	}, nil
}

func (s *IndexerServer) GetIndexerStats(ctx context.Context, req *pb.GetIndexerStatsRequest) (*pb.GetIndexerStatsResponse, error) {
	log.Printf("GetIndexerStats called")

	totalPets, totalTransfers, status, err := s.db.GetIndexerStats()
	if err != nil {
		log.Printf("Error getting indexer stats: %v", err)
		return &pb.GetIndexerStatsResponse{
			Success: false,
			Error:   fmt.Sprintf("Failed to get stats: %v", err),
		}, nil
	}

	currentBlock, err := s.listener.GetCurrentBlockNumber()
	if err != nil {
		log.Printf("Error getting current block number: %v", err)
		currentBlock = 0
	}

	return &pb.GetIndexerStatsResponse{
		Success:            true,
		TotalPetsTracked:   totalPets,
		TotalTransfers:     totalTransfers,
		LastIndexedBlock:   status.LastIndexedBlock,
		CurrentBlockNumber: int64(currentBlock),
		IsSyncing:          status.IsSyncing,
		LastSyncTime:       status.LastSyncTime.Format(time.RFC3339),
	}, nil
}

func (s *IndexerServer) HealthCheck(ctx context.Context, req *pb.HealthCheckRequest) (*pb.HealthCheckResponse, error) {
	dbConnected := true
	if err := s.db.Ping(); err != nil {
		dbConnected = false
		log.Printf("Database health check failed: %v", err)
	}

	blockchainConnected := s.listener.IsConnected()

	status := pb.HealthCheckResponse_SERVING
	message := "Service is healthy"

	if !dbConnected || !blockchainConnected {
		status = pb.HealthCheckResponse_NOT_SERVING
		message = fmt.Sprintf("Service unhealthy - DB: %v, Blockchain: %v", dbConnected, blockchainConnected)
	}

	return &pb.HealthCheckResponse{
		Status:              status,
		Message:             message,
		Timestamp:           time.Now().Format(time.RFC3339),
		Version:             s.cfg.ServiceVersion,
		DatabaseConnected:   dbConnected,
		BlockchainConnected: blockchainConnected,
	}, nil
}

func StartGRPCServer(database *db.PostgresDB, blockchainListener *listener.BlockchainListener, cfg *config.Config) error {
	lis, err := net.Listen("tcp", fmt.Sprintf(":%s", cfg.GRPCPort))
	if err != nil {
		return fmt.Errorf("failed to listen: %w", err)
	}

	grpcServer := grpc.NewServer()

	// Register indexer service
	indexerServer := NewIndexerServer(database, blockchainListener, cfg)
	pb.RegisterIndexerServiceServer(grpcServer, indexerServer)

	// Register health check service
	healthServer := health.NewServer()
	grpc_health_v1.RegisterHealthServer(grpcServer, healthServer)
	healthServer.SetServingStatus("indexer.IndexerService", grpc_health_v1.HealthCheckResponse_SERVING)

	log.Printf("gRPC server listening on port %s", cfg.GRPCPort)

	if err := grpcServer.Serve(lis); err != nil {
		return fmt.Errorf("failed to serve: %w", err)
	}

	return nil
}
