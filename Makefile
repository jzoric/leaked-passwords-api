.PHONY: build run

build:
	@echo "Building application..."
	go build -v -o bin/leaked-passwords-api .

run: build
	@echo "Running application..."
	GIN_MODE=debug ./bin/leaked-passwords-api

deps:
	@echo "Installing dependencies..."
	go mod download
	go mod tidy

lint:
	# Check https://golangci-lint.run/
	@echo "Running linter..."
	golangci-lint run ./...

fmt:
	@echo "Formatting code..."
	go fmt ./...