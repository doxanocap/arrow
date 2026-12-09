.DEFAULT_GOAL := help
# dist and release take an explicit semantic version; build uses "dev".
VERSION ?=
APP_PKG := github.com/doxanocap/arrow/cli/internal/app

.PHONY: help build test dist release
help:
	@printf '%s\n' \
	  'make build                  Бинарник для разработки: bin/arrow' \
	  'make test                   Тесты сервера и клиента' \
	  'make dist VERSION=x.y.z     Архивы darwin arm64 и amd64, checksums.txt, latest, install.sh в dist/' \
	  'make release VERSION=x.y.z  Полный выпуск с git push. Только владелец.'

build:
	cp docs/SKILL.md cli/internal/app/skill/SKILL.md
	mkdir -p bin
	cd cli && go build -ldflags "-X '$(APP_PKG).clientVersion=$(or $(VERSION),dev)'" -o ../bin/arrow ./cmd/arrow

test:
	cp docs/SKILL.md cli/internal/app/skill/SKILL.md
	$(MAKE) -C server test
	$(MAKE) -C cli test

dist:
	@test -n "$(VERSION)" || { echo 'make dist: укажите VERSION=x.y.z' >&2; exit 2; }
	/bin/sh deploy/dist.sh "$(VERSION)"

release:
	@test -n "$(VERSION)" || { echo 'make release: укажите VERSION=x.y.z' >&2; exit 2; }
	/bin/sh deploy/check.sh "$(VERSION)"
	/bin/sh deploy/dist.sh "$(VERSION)"
	/bin/sh deploy/verify.sh "$(VERSION)"
	/bin/sh deploy/publish.sh "$(VERSION)"
	/bin/sh deploy/push.sh "$(VERSION)"
