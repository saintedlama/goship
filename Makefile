BIN := bin/goship
MIN_COVERAGE ?= 75

.PHONY: build run test clean help

build: ## Build the goship binary
	go build -o $(BIN) .

run: build ## Build and run goship locally
	./$(BIN) -C $(or $(WORKING_DIRECTORY),.)

test: ## Run goship tests with all checks and statement coverage MIN_COVERAGE
	go run . --checks all --min-coverage $(MIN_COVERAGE) --rerun-fails 1

clean: ## Remove build artifacts
	rm -rf bin/

help: ## Show this help
	@grep -E '^[a-zA-Z_-]+:.*##' $(MAKEFILE_LIST) | awk 'BEGIN {FS=":.*##"}; {printf "  %-12s %s\n", $$1, $$2}'
