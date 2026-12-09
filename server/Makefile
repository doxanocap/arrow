.DEFAULT_GOAL := help

TEST_PACKAGES := ./internal/domain/service/... ./internal/io/api ./internal/io/api/controllers/... ./internal/domain/cli/... ./internal/apps/...
TEST_FLAGS ?= -count=1 -timeout=90s
OUTPUT ?= $(CURDIR)/bin/arrow-engine
CLI_OUTPUT ?= $(CURDIR)/bin/arrow-dev
ENV ?= dev
VERSION ?= dev
COMMIT ?= unknown
BUILD_DATE ?= unknown
VERSION_PKG := github.com/doxanocap/arrow/server/internal/pkg/versions
HOME_PKG := github.com/doxanocap/arrow/server/internal/domain/cli/home

.PHONY: help build build-cli run test docs build-swagger

help:
	@printf '%s\n' \
	  'make build         Build the engine; OUTPUT selects the executable path' \
	  'make build-cli     Build the arrow binary (window, arrow cli, update); CLI_OUTPUT selects the path' \
	  'make run ENV=dev   Build and start the selected configuration profile' \
	  'make test          Run server tests' \
	  'make docs          Generate API docs with the installed swag tool'

build:
	mkdir -p "$(dir $(OUTPUT))"
	go build -ldflags '-X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).Commit=$(COMMIT) -X $(VERSION_PKG).Date=$(BUILD_DATE)' -o "$(OUTPUT)" ./cmd/api

build-cli:
	mkdir -p "$(dir $(CLI_OUTPUT))"
	go build -ldflags "-X '$(HOME_PKG).ClientVersion=$(VERSION)'" -o "$(CLI_OUTPUT)" ./cmd/cli

run: build
	"$(OUTPUT)" -env="$(ENV)"

test:
	go test $(TEST_FLAGS) $(TEST_PACKAGES)

docs:
	swag fmt -d cmd/api,internal/io/api/controllers
	swag init -d ./cmd/api,./internal -g main.go --parseInternal --parseGoList=false --exclude ./internal/domain/cli,./internal/apps/cli -o docs

build-swagger: docs
