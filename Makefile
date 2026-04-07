.PHONY: build run snapshot fmt imports test vet lint vuln deadcode check

APP := speedtest-tui
PKG := ./cmd/speedtest-tui

build:
	go build -o $(APP) $(PKG)
	GOOS=linux GOARCH=arm64 go build -o $(APP)-linux-arm64 $(PKG)

run:
	go run $(PKG) run

snapshot:
	go run $(PKG) snapshot

fmt:
	@gofmt -l $$(find . -name '*.go' ! -path './.git/*')

imports:
	@goimports -l $$(find . -name '*.go' ! -path './.git/*')

test:
	go test ./...

vet:
	go vet ./...

lint:
	golangci-lint run

vuln:
	govulncheck ./...

deadcode:
	deadcode $$(go list ./... | grep -v /testutil)

check: fmt imports test vet lint vuln deadcode
