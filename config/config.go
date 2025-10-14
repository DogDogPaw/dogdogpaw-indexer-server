package config

import (
	"log"
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	// Server
	GRPCPort string
	HTTPPort string

	// Blockchain
	RPCUrl               string
	PetDIDRegistryAddr   string
	StartBlock           int64
	ChainID              int64

	// Database
	DBHost     string
	DBPort     string
	DBUser     string
	DBPassword string
	DBName     string
	DBSSLMode  string

	// Service
	ServiceVersion string
	LogLevel       string
}

func Load() *Config {
	// Load .env file if exists
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using environment variables")
	}

	startBlock, _ := strconv.ParseInt(getEnv("START_BLOCK", "0"), 10, 64)
	chainID, _ := strconv.ParseInt(getEnv("CHAIN_ID", "1337"), 10, 64)

	return &Config{
		// Server
		GRPCPort: getEnv("GRPC_PORT", "50052"),
		HTTPPort: getEnv("HTTP_PORT", "8080"),

		// Blockchain
		RPCUrl:               getEnv("RPC_URL", "http://localhost:8545"),
		PetDIDRegistryAddr:   getEnv("PET_DID_REGISTRY_ADDRESS", ""),
		StartBlock:           startBlock,
		ChainID:              chainID,

		// Database
		DBHost:     getEnv("DB_HOST", "localhost"),
		DBPort:     getEnv("DB_PORT", "5432"),
		DBUser:     getEnv("DB_USER", "postgres"),
		DBPassword: getEnv("DB_PASSWORD", "postgres"),
		DBName:     getEnv("DB_NAME", "blockchain_indexer"),
		DBSSLMode:  getEnv("DB_SSL_MODE", "disable"),

		// Service
		ServiceVersion: getEnv("SERVICE_VERSION", "1.0.0"),
		LogLevel:       getEnv("LOG_LEVEL", "info"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
