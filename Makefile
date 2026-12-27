BIN     := bin/stratakeep
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test lint serve docker clean

build:
	go build -trimpath -ldflags "$(LDFLAGS)" -o $(BIN) ./cmd/stratakeep

test:
	go test -race ./...

lint:
	golangci-lint run ./...

serve: build
	$(BIN) serve

docker:
	docker build --build-arg VERSION=$(VERSION) -t stratakeep:$(VERSION) .

clean:
	rm -rf bin dist
