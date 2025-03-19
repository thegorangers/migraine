build-cli:
	go build -ldflags -s -o build/migraine-cli cmd/cli/main.go
run-cli: build-cli
	./build/migraine-cli
cli-init: build-cli
	./build/migraine-cli init
lint:
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@v1.63.4
	@golangci-lint run
sqlc:
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.26.0
	@sqlc generate
