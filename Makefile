SHELL := /bin/bash
VERSION := $(shell tr -d '[:space:]' < services/mol-core-go/internal/version/VERSION)

.PHONY: verify test cover data web build release clean run docker

verify:
	bash verify.sh

test:
	cd services/mol-core-go && go test -count=1 ./...

cover:
	cd services/mol-core-go && go test -count=1 -cover ./...

data:
	cd scripts/gen_zmra3_profile && go run . -root ../..
	cd services/mol-core-go && go run ./cmd/genwebassets/main.go -root ../..

web:
	go run web/build.go

build:
	cd services/mol-core-go && CGO_ENABLED=0 go build -ldflags="-s -w" -o ../../dist/molstudio-server-$(VERSION)-linux-amd64 ./cmd/server

release:
	bash scripts/release.sh

run:
	cd services/mol-core-go && go run ./cmd/server -addr 127.0.0.1:8080

docker:
	docker build -t ra3-molstudio:$(VERSION) .

clean:
	rm -rf dist
