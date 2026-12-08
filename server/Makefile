.DEFAULT_GOAL := help

TEST_PACKAGES := ./internal/domain/service/... ./internal/io/api ./internal/io/api/controllers/...
TEST_FLAGS ?= -count=1 -timeout=90s
OUTPUT ?= $(CURDIR)/bin/arrow-engine
ENV ?= dev
VERSION ?= dev
COMMIT ?= unknown
BUILD_DATE ?= unknown
VERSION_PKG := github.com/doxanocap/arrow/server/internal/pkg/versions

.PHONY: help build run test test-integration docs build-swagger

help:
	@printf '%s\n' \
	  'make build         Build the engine; OUTPUT selects the executable path' \
	  'make run ENV=dev   Build and start the selected configuration profile' \
	  'make test          Run server tests' \
	  'make test-integration  Run isolated API integration scenarios' \
	  'make docs          Generate API docs with the installed swag tool'

build:
	mkdir -p "$(dir $(OUTPUT))"
	go build -ldflags '-X $(VERSION_PKG).Version=$(VERSION) -X $(VERSION_PKG).Commit=$(COMMIT) -X $(VERSION_PKG).Date=$(BUILD_DATE)' -o "$(OUTPUT)" ./cmd/api

run: build
	"$(OUTPUT)" -env="$(ENV)"

test:
	go test $(TEST_FLAGS) $(TEST_PACKAGES)

test-integration:
	go test $(TEST_FLAGS) ./internal/io/api

docs:
	swag fmt -d cmd/api,internal/io/api/controllers
	swag init -d ./cmd/api,./internal -g main.go --parseInternal --parseGoList=false -o docs

build-swagger: docs
