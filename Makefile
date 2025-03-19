build-cli:
	go build -ldflags -s -o build/migraine-cli cmd/cli/main.go
run-cli: build-cli
	./build/migraine-cli --dsn dsn-flag
cli-init: build-cli
	./build/migraine-cli init --dsn dsn-flag
lint:
	golangci-lint run ./...
sqlc:
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.26.0
	@sqlc generate
