.PHONY: test run build web-build

test:
	go test ./...

run:
	go run ./cmd/server

build:
	mkdir -p bin
	CGO_ENABLED=0 go build -o bin/darkoob-panel ./cmd/server
	CGO_ENABLED=0 go build -o bin/mahdieh-agent ./cmd/agent

web-build:
	cd web && npm install && npm run build
