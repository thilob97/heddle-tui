.PHONY: build test integration install dist demo

PREFIX ?= $(HOME)/.local
VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo unbekannt)
DATE := $(shell git log -1 --format=%cs 2>/dev/null || echo unbekannt)
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo ohne-Git)
LDFLAGS := -X main.buildVersion=$(VERSION) -X main.buildDate=$(DATE) -X main.buildCommit=$(COMMIT)

build:
	go build -o bin/heddle-tui ./cmd/heddle-tui

test:
	@test -z "$$(gofmt -l .)" || (gofmt -l . && false)
	go vet ./...
	go test ./...

# Integrationstest gegen ein echtes heddle; HEDDLE_BIN muss gesetzt sein.
integration:
	@test -n "$(HEDDLE_BIN)" || (echo "integration: HEDDLE_BIN fehlt" >&2; false)
	HEDDLE_BIN="$(HEDDLE_BIN)" go test -tags=integration ./...

install:
	@mkdir -p "$(PREFIX)/bin"
	@tmp="$(PREFIX)/bin/.heddle-tui.$$$$.tmp"; \
	trap 'rm -f "$$tmp"' EXIT HUP INT TERM; \
	go build -ldflags '$(LDFLAGS)' -o "$$tmp" ./cmd/heddle-tui && \
	chmod 0755 "$$tmp" && \
	mv -f "$$tmp" "$(PREFIX)/bin/heddle-tui"
	@echo "installiert: $(PREFIX)/bin/heddle-tui ($(VERSION))"

dist:
	@DIST_VERSION="$(DIST_VERSION)" FORCE="$(FORCE)" ./scripts/dist.sh

demo:
	./scripts/demo.sh
