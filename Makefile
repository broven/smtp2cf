BINARY := smtp2cf
PKG := github.com/broven/smtp2cf
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: build test vet run-dev docker-build tidy clean hash

build:
	CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(BINARY) ./cmd/$(BINARY)

test:
	go test ./... -count=1

vet:
	go vet ./...

tidy:
	go mod tidy

run-dev:
	BACKEND=dev LOG_FORMAT=text go run ./cmd/$(BINARY) -config config.example.yaml

# Usage: make hash PW=mypassword
hash:
	@go run ./cmd/$(BINARY) -hash "$(PW)"

docker-build:
	docker build -t ghcr.io/broven/smtp2cf:$(VERSION) .

clean:
	rm -rf bin maildrop *.db
