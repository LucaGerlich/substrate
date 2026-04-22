.PHONY: build test test-cover run clean lint fmt test-integration editor-build

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS := -ldflags "-X main.version=$(VERSION)"

editor-build:
	cd editor && npm ci && npm run build
	rm -rf internal/editorfs/dist
	mkdir -p internal/editorfs
	cp -r editor/dist internal/editorfs/dist

build: editor-build
	go build $(LDFLAGS) -o bin/substrate ./cmd/substrate

test:
	go test ./... -v -race -count=1

test-cover:
	go test ./... -coverprofile=coverage.out -covermode=atomic
	go tool cover -func=coverage.out

run:
	go run ./cmd/substrate

clean:
	rm -rf bin/ coverage.out
	rm -rf editor/node_modules editor/dist

lint:
	go vet ./...

fmt:
	gofmt -w -s .

test-integration:
	go test -tags integration -v -count=1 .
