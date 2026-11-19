.PHONY: all lib test test-race lint fmt format vet check coverage clean sync sync-local

all: lib test

# Build jobs for the library build. Override on a shared machine: make JOBS=4 lib
JOBS ?= $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)

lib: csuzume/data/core.dic

# Compile the dictionaries from the vendored TSV sources. The .dic files are
# build artifacts (not tracked upstream), so they are generated here and then
# embedded into the Go package by embed.go.
csuzume/data/core.dic: csuzume/build/lib/libsuzume.a
	cd csuzume && cmake --build build --target build-dict

# BUILD_CLI stays on: the native CLI is what compiles the TSV sources into the
# .dic files the build-dict target produces.
csuzume/build/lib/libsuzume.a: csuzume/CMakeLists.txt
	cd csuzume && cmake -B build -DCMAKE_BUILD_TYPE=Release -DBUILD_TESTING=OFF -DSUZUME_INSTALL=OFF -DBUILD_CLI=ON && cmake --build build --parallel $(JOBS)

csuzume/CMakeLists.txt:
	./sync-upstream.sh

test: lib
	go test ./... -count=1

test-race: lib
	go test -race ./... -count=1

lint:
	golangci-lint run ./...

fmt:
	gofmt -w .
	@if command -v goimports >/dev/null 2>&1; then \
		goimports -w -local github.com/libraz/go-suzume .; \
	else \
		echo "goimports not found; skipping import grouping (install: go install golang.org/x/tools/cmd/goimports@latest)"; \
	fi

format: fmt

vet:
	go vet ./...

check: vet lint

coverage: lib
	go test -coverprofile=coverage.txt -covermode=atomic ./...
	go tool cover -html=coverage.txt -o coverage.html

clean:
	rm -rf csuzume/build coverage.txt coverage.html

sync:
	./sync-upstream.sh

sync-local:
	./sync-upstream.sh --local
