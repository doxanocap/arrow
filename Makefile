.DEFAULT_GOAL := help
# dist and release take an explicit semantic version; build uses "dev".
VERSION ?=
APP_PKG := github.com/doxanocap/arrow/cli/internal/app

.PHONY: help build test dist release
help:
	@printf '%s\n' \
	  'make build                  Development binary: bin/arrow' \
	  'make test                   Server and client tests' \
	  'make dist VERSION=x.y.z     Archives for darwin arm64 and amd64, checksums.txt, latest, install.sh in dist/' \
	  'make release VERSION=x.y.z  Full release with git push. Owner only.'

build:
	cp docs/SKILL.md cli/internal/app/skill/SKILL.md
	mkdir -p bin
	cd cli && go build -ldflags "-X '$(APP_PKG).clientVersion=$(or $(VERSION),dev)'" -o ../bin/arrow ./cmd/arrow

test:
	cp docs/SKILL.md cli/internal/app/skill/SKILL.md
	$(MAKE) -C server test
	$(MAKE) -C cli test

dist:
	@test -n "$(VERSION)" || { echo 'make dist: set VERSION=x.y.z' >&2; exit 2; }
	/bin/sh deploy/dist.sh "$(VERSION)"

release:
	@test -n "$(VERSION)" || { echo 'make release: set VERSION=x.y.z' >&2; exit 2; }
	/bin/sh deploy/check.sh "$(VERSION)"
	/bin/sh deploy/dist.sh "$(VERSION)"
	/bin/sh deploy/verify.sh "$(VERSION)"
	/bin/sh deploy/publish.sh "$(VERSION)"
	/bin/sh deploy/push.sh "$(VERSION)"
