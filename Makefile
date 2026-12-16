SHELL := /bin/bash
VERSION := $(shell tr -d '[:space:]' < services/mol-core-go/internal/version/VERSION)

.PHONY: verify test cover data web build release clean run docker train-parity train-physics train-ml eval-model test-train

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

train-parity:
	python3 scripts/train_decision_model.py verify-parity

train-physics:
	python3 scripts/train_decision_model.py train-physics --config training/configs/physics_calibration.json --eval-holdout

train-ml:
	python3 scripts/train_decision_model.py train-ml --config training/configs/ml_linear.json --eval-holdout
	python3 scripts/train_decision_model.py train-ml --config training/configs/ml_mlp.json --eval-holdout

eval-model:
	python3 scripts/train_decision_model.py evaluate --dataset datasets/zmra3_holdout_v1.json

test-train:
	python3 -m unittest discover -s training/tests -v
