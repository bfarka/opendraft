BINARY := opendraft
CMD := ./cmd/opendraft

.PHONY: build run test coverage vet fmt fmt-check lint check hooks clean

build:
	go build -o bin/$(BINARY) $(CMD)

run:
	go run $(CMD)

test:
	go test -v -race ./...

coverage:
	go test -race -coverprofile=coverage.out -covermode=atomic ./...
	go tool cover -func=coverage.out
	go tool cover -html=coverage.out -o coverage.html

vet:
	go vet ./...

fmt:
	gofmt -w .

fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Unformatted files:"; \
		echo "$$unformatted"; \
		exit 1; \
	fi

lint:
	@if command -v golangci-lint >/dev/null 2>&1; then \
		golangci-lint run ./...; \
	else \
		go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run ./...; \
	fi

check: fmt-check vet lint test

hooks:
	git config core.hooksPath .githooks

clean:
	rm -rf bin/ coverage.txt coverage.out coverage.html coverage-baseline.txt junit.xml
