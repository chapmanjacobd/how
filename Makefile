# Makefile for how.

SHELL := /bin/sh

GO ?= go
LINT := golangci-lint
BINARY := how
BIN_DIR := bin
BIN := $(BIN_DIR)/$(BINARY)

PREFIX ?= $(HOME)/.local
BINDIR ?= $(PREFIX)/bin
DESTDIR ?=

GOFLAGS ?=
LDFLAGS ?=
GO_SOURCES := $(shell find . -name '*.go' -not -path './.git/*')

.PHONY: all build install install-local test test-race vet lint fmt fmt-check check tidy clean run help recipes recipes-check bump-snapshots

all: build

build: $(BIN)

$(BIN): $(GO_SOURCES) go.mod go.sum
	@mkdir -p $(BIN_DIR)
	$(GO) build $(GOFLAGS) -trimpath -ldflags '$(LDFLAGS)' -o $@ .

install:
	$(GO) install $(GOFLAGS) .

install-local: build
	install -d $(DESTDIR)$(BINDIR)
	install -m 0755 $(BIN) $(DESTDIR)$(BINDIR)/$(BINARY)

test:
	$(GO) test $(GOFLAGS) ./...

test-race:
	$(GO) test $(GOFLAGS) -race ./...

vet:
	$(GO) vet $(GOFLAGS) ./...

lint:
	$(LINT) run --fix ./...

fmt:
	gofmt -w $(GO_SOURCES)

fmt-check:
	@files="$$(gofmt -l $(GO_SOURCES))"; \
	if [ -n "$$files" ]; then \
		printf 'gofmt needed:\n%s\n' "$$files"; \
		exit 1; \
	fi

recipes:
	$(GO) run ./internal/recipes/cmd/cleanrecipes $(ARGS)

recipes-check:
	$(GO) run ./internal/recipes/cmd/cleanrecipes -check

bump-snapshots:
	$(GO) run ./internal/manifest/cmd/bumpsnapshots -write

check: fmt-check vet recipes-check test

tidy:
	$(GO) mod tidy -go=1.24.0

clean:
	rm -rf $(BIN_DIR)

run: build
	./$(BIN) $(ARGS)

help:
	@printf '%s\n' \
		'Usage: make [target]' \
		'' \
		'Targets:' \
		'  build          build ./$(BIN)' \
		'  install        go install into GOBIN or GOPATH/bin' \
		'  install-local  install to $$PREFIX/bin (default ~/.local/bin)' \
		'  test           run unit tests' \
		'  test-race      run unit tests with the race detector' \
		'  vet            run go vet' \
		'  lint           run golangci-lint with autofix' \
		'  fmt            format Go files' \
		'  fmt-check      fail if any Go file is not formatted' \
		'  check          run fmt-check, vet, recipes-check, and tests' \
		'  recipes        normalize and deduplicate recipes.json' \
		'  recipes-check  fail when recipes.json needs cleanup' \
		'  bump-snapshots update the pinned tldr and cheat revisions' \
		'  tidy           tidy go.mod with the Go 1.24 language version' \
		'  run            build and run; pass arguments with ARGS="..."' \
		'  clean          remove build output' \
		'  help           show this message'
