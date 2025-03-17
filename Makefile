build-cli:
	go build -ldflags -s -o build/migraine-cli cmd/cli/main.go
run-cli: build-cli
	./build/migraine-cli
cli-init: build-cli
	./build/migraine-cli init
lint:
	golangci-lint run ./...
