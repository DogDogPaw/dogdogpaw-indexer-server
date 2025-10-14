package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"blockchain-indexer/config"
	"blockchain-indexer/internal/db"
	"blockchain-indexer/internal/grpc"
	"blockchain-indexer/internal/listener"
)

func main() {
	log.Println("Starting Blockchain Indexer Service...")

	// Load configuration
	cfg := config.Load()
	log.Printf("Configuration loaded - RPC: %s, Contract: %s", cfg.RPCUrl, cfg.PetDIDRegistryAddr)

	// Initialize database
	database, err := db.NewPostgresDB(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer database.Close()

	// Initialize database schema
	if err := database.InitSchema(); err != nil {
		log.Fatalf("Failed to initialize database schema: %v", err)
	}

	// Initialize blockchain listener
	blockchainListener, err := listener.NewBlockchainListener(cfg, database)
	if err != nil {
		log.Fatalf("Failed to initialize blockchain listener: %v", err)
	}
	defer blockchainListener.Close()

	// Start blockchain listener
	if err := blockchainListener.Start(); err != nil {
		log.Fatalf("Failed to start blockchain listener: %v", err)
	}

	// Start gRPC server in a goroutine
	go func() {
		if err := grpc.StartGRPCServer(database, blockchainListener, cfg); err != nil {
			log.Fatalf("Failed to start gRPC server: %v", err)
		}
	}()

	log.Println("Blockchain Indexer Service started successfully")
	log.Printf("gRPC server listening on port %s", cfg.GRPCPort)

	// Wait for interrupt signal to gracefully shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Blockchain Indexer Service...")
}
