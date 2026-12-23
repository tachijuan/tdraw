.PHONY: build test run clean vet

BINARY=tdraw
BUILD_DIR=build

build:
	go build -o $(BUILD_DIR)/$(BINARY) ./cmd/tdraw

test:
	go test ./...

run: build
	./$(BUILD_DIR)/$(BINARY)

vet:
	go vet ./...

clean:
	rm -rf $(BUILD_DIR)