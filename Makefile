.PHONY: proto build run docker-build docker-run clean

# Generate protobuf code
proto:
	protoc --go_out=. --go_opt=paths=source_relative \
		--go-grpc_out=. --go-grpc_opt=paths=source_relative \
		proto/indexer.proto

# Install dependencies
deps:
	go mod download
	go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest

# Build the application
build: proto
	go build -o bin/indexer ./cmd/indexer

# Run the application
run:
	go run ./cmd/indexer/main.go

# Build Docker image
docker-build:
	docker build -t blockchain-indexer:latest .

# Run Docker container
docker-run:
	docker run --env-file .env -p 50052:50052 blockchain-indexer:latest

# Clean build artifacts
clean:
	rm -rf bin/
	rm -f proto/*.pb.go

# Run tests
test:
	go test -v ./...

# Format code
fmt:
	go fmt ./...

# Lint code
lint:
	golangci-lint run
