GO ?= go
BIN := bin/aop
PASSING := traces/conformant.jsonl traces/minimal.jsonl traces/over-rejection.jsonl traces/conformant-law5-precedence.jsonl

.PHONY: build test lint check clean

build:
	$(GO) build -o $(BIN) ./cmd/aop

test:
	$(GO) test ./...

lint:
	@unformatted="$$(gofmt -l .)"; if [ -n "$$unformatted" ]; then echo "gofmt:"; echo "$$unformatted"; exit 1; fi
	$(GO) vet ./...
	@if command -v golangci-lint >/dev/null 2>&1; then golangci-lint run --no-config ./...; else echo "golangci-lint not installed; skipped"; fi

check: build
	./$(BIN) check $(PASSING)

clean:
	rm -rf bin
