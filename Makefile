# Makefile for genkit-chatbot

BIN_DIR=bin
BINARY_NAME=$(BIN_DIR)/chatbot
COVERAGE_DIR=coverage
COVERAGE_FILE=$(COVERAGE_DIR)/coverage.out

.PHONY: all build test coverage clean run

all: test build

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BINARY_NAME) main.go

test:
	go test -v ./internal/...

coverage:
	@mkdir -p $(COVERAGE_DIR)
	go test -coverprofile=$(COVERAGE_FILE) ./internal/...
	go tool cover -func=$(COVERAGE_FILE)
	@echo "To view HTML coverage: go tool cover -html=$(COVERAGE_FILE)"

clean:
	rm -rf $(BIN_DIR) $(COVERAGE_DIR)
	go clean

run: build
	./$(BINARY_NAME)
