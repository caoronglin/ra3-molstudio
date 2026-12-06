.PHONY: test build run docker

test:
	cd services/mol-core-go && go test -v ./...

build:
	cd services/mol-core-go && CGO_ENABLED=0 go build -ldflags="-s -w" -o ../../ra3-molstudio ./cmd/server

run:
	cd services/mol-core-go && go run ./cmd/server -addr :8080

docker:
	docker build -t ra3-molstudio:v4.1 .
