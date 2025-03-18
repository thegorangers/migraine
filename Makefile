build-cli:
	go build -ldflags -s -o build/migraine-cli cmd/cli/main.go
run-cli: build-cli
	./build/migraine-cli --dsn dsn-flag
cli-init: build-cli
	./build/migraine-cli init --dsn dsn-flag
lint:
	golangci-lint run ./...
