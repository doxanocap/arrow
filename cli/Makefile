.DEFAULT_GOAL := help
OUTPUT ?= $(CURDIR)/bin/arrow-dev
ARGS ?=
APP_PKG := github.com/doxanocap/arrow/cli/internal/app
SOURCE_ROOT := $(abspath ..)
VERSION ?= dev
OVERLAY ?=

.PHONY: help build run test
help:
	@printf '%s\n' 'make build    Build bin/arrow-dev; OUTPUT selects another path' 'arrow update  Update the global CLI and its local server' 'make run ARGS="…"  Run the installed CLI' 'make test     Test CLI packages'
build:
	mkdir -p "$(dir $(OUTPUT))"
	@set -eu; tmp=$$(mktemp "$(OUTPUT).XXXXXX"); trap 'rm -f "$$tmp"' EXIT; \
	go build $(if $(OVERLAY),-overlay "$(OVERLAY)") -ldflags "-X '$(APP_PKG).sourceRoot=$(SOURCE_ROOT)' -X '$(APP_PKG).clientVersion=$(VERSION)'" -o "$$tmp" ./cmd/arrow; \
	chmod 700 "$$tmp"; mv -f "$$tmp" "$(OUTPUT)"
run:
	"$(HOME)/.local/bin/arrow" $(ARGS)
test:
	go test ./...
