UNPACKERR_DIR ?= ../unpackerr
UNPACKERR_BIN ?= $(abspath $(UNPACKERR_DIR)/unpackerr)
# A relative override must be the same file for the build (cwd is UNPACKERR_DIR)
# and for go test (cwd becomes test/ui).
UI_BIN := $(abspath $(UNPACKERR_BIN))

.PHONY: all test test-unit test-ui faker inject unpackerr unpackerr-ui frontend lint

all: test-unit

unpackerr:
	@if { [ -n "$$UNPACKERR_BIN" ] && [ -x "$$UNPACKERR_BIN" ]; } || [ -x "$(UNPACKERR_BIN)" ]; then \
		exit 0; \
	fi; \
	cd "$(UNPACKERR_DIR)" && go build -o unpackerr .

test-unit:
	go test -race -count=1 ./internal/...

test: unpackerr
	UNPACKERR_BIN="$(UNPACKERR_BIN)" go test -tags=integration -timeout 5m -count=1 -v ./test/...

frontend:
	cd "$(UNPACKERR_DIR)/frontend" && npm ci && npm run build

unpackerr-ui: frontend
	cd "$(UNPACKERR_DIR)" && go build -o "$(UI_BIN)" .

test-ui: unpackerr-ui
	UNPACKERR_BIN="$(UI_BIN)" go test -tags='integration ui' -timeout 3m -count=1 -v ./test/ui

faker:
	go build -o faker ./cmd/faker

inject:
	go build -o inject ./cmd/inject

lint:
	golangci-lint run ./...
