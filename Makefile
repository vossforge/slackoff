# Copyright (c) 2026 Adrian Voss
# SPDX-License-Identifier: MIT
#
# Slackoff: test, build, package.
#
#   make test    format check, vet, tests, leak check, licence check
#   make build   the program for this machine, in build/
#   make run     build and start it with demo data
#   make dist    archives for macOS and Linux, in dist/
#   make container-check   build the container and check it end to end (Docker)

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
PKG     := github.com/vossforge/slackoff
LDFLAGS := -s -w -X $(PKG)/internal/app.Version=$(VERSION)
TARGETS := darwin/arm64 darwin/amd64 linux/amd64 linux/arm64

# -trimpath keeps the builder's folders out of the program.
BUILD := CGO_ENABLED=0 go build -trimpath -ldflags "$(LDFLAGS)"

.PHONY: test build run dist clean container-check

test:
	@unformatted=$$(gofmt -l .); if [ -n "$$unformatted" ]; then echo "run gofmt on:"; echo "$$unformatted"; exit 1; fi
	go vet ./...
	go test ./...
	sh scripts/leakcheck.sh
	sh scripts/licencecheck.sh

build:
	$(BUILD) -o build/slackoff ./cmd/slackoff

run: build
	./build/slackoff

dist: test
	rm -rf dist
	go build -o build/notices ./tools/notices
	@for target in $(TARGETS); do \
		os=$${target%/*}; arch=$${target#*/}; \
		out=dist/slackoff_$(VERSION)_$${os}_$${arch}; \
		echo "building $$os/$$arch"; \
		GOOS=$$os GOARCH=$$arch $(BUILD) -o $$out/slackoff ./cmd/slackoff || exit 1; \
		cp LICENSE README.md $$out/ || exit 1; \
		GOOS=$$os GOARCH=$$arch ./build/notices > $$out/THIRD_PARTY_LICENSES.txt || exit 1; \
	done
	SOURCE_DATE_EPOCH=$$(git log -1 --format=%ct 2>/dev/null || echo 0) go run ./tools/pack dist

container-check:
	docker compose build
	sh scripts/containercheck.sh

clean:
	rm -rf build dist
