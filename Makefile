# gomaptoposter — build / test / run

BINARY      := gomaptoposter
PKG         := ./...
GO          := go
GOFLAGS     ?=
# Pass arguments to `make run`, e.g.:
#   make run ARGS="-c Paris -C France -t noir -d 10000"
#   make run ARGS="--gpx testdata/paris_loop.gpx -t noir"
ARGS        ?=

.DEFAULT_GOAL := help

## help: list available targets
.PHONY: help
help:
	@echo "gomaptoposter targets:"
	@grep -E '^## ' $(MAKEFILE_LIST) | sed 's/## /  /'

## build: compile the binary into ./gomaptoposter
.PHONY: build
build:
	$(GO) build $(GOFLAGS) -o $(BINARY) .

## run: build and run with ARGS (e.g. make run ARGS="-c Paris -C France")
.PHONY: run
run: build
	./$(BINARY) $(ARGS)

## test: run the unit test suite
.PHONY: test
test:
	$(GO) test $(GOFLAGS) $(PKG)

## test-v: run tests with verbose output
.PHONY: test-v
test-v:
	$(GO) test $(GOFLAGS) -v $(PKG)

## cover: run tests and open an HTML coverage report
.PHONY: cover
cover:
	$(GO) test $(GOFLAGS) -coverprofile=coverage.out $(PKG)
	$(GO) tool cover -html=coverage.out

## vet: run go vet
.PHONY: vet
vet:
	$(GO) vet $(PKG)

## fmt: format all Go source
.PHONY: fmt
fmt:
	$(GO) fmt $(PKG)

## fmt-check: fail if any file is not gofmt-clean
.PHONY: fmt-check
fmt-check:
	@unformatted=$$(gofmt -l .); \
	if [ -n "$$unformatted" ]; then \
		echo "Not gofmt-clean:"; echo "$$unformatted"; exit 1; \
	fi

## tidy: sync go.mod / go.sum
.PHONY: tidy
tidy:
	$(GO) mod tidy

## check: fmt-check + vet + test (CI gate)
.PHONY: check
check: fmt-check vet test

## install: install the binary into the Go bin directory
.PHONY: install
install:
	$(GO) install $(GOFLAGS) .

## clean: remove the binary, coverage, and generated runtime dirs
.PHONY: clean
clean:
	rm -f $(BINARY) coverage.out
	rm -rf posters cache fonts/cache

## clean-cache: clear only the downloaded OSM/font caches (keep posters)
.PHONY: clean-cache
clean-cache:
	rm -rf cache fonts/cache
