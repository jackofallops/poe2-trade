.PHONY: test bench run build build-cli build-overlay package-darwin

VERSION ?= 0.1.2
WAILS_TAGS := production
VERSION_PKG := github.com/jackofallops/poe2-trade/internal/version.Version
UNAME_S := $(shell uname -s)

ifeq ($(UNAME_S),Darwin)
  OVERLAY_ENV := CGO_CFLAGS="-mmacosx-version-min=13.0"
  OVERLAY_LDFLAGS := -ldflags '-s -w -X $(VERSION_PKG)=$(VERSION) -extldflags "-mmacosx-version-min=13.0"'
  TEST_LDFLAGS := -ldflags '-extldflags "-mmacosx-version-min=13.0"'
else
  OVERLAY_LDFLAGS := -ldflags '-s -w -X $(VERSION_PKG)=$(VERSION)'
endif

CLI_LDFLAGS := -ldflags '-s -w -X $(VERSION_PKG)=$(VERSION)'

test:
	$(OVERLAY_ENV) go test -race -v $(TEST_LDFLAGS) ./...

bench:
	$(OVERLAY_ENV) go test -bench=. -benchmem $(TEST_LDFLAGS) ./internal/...

run: build-overlay
	./bin/poe2-overlay

build: build-cli build-overlay

build-cli:
	go build -trimpath $(CLI_LDFLAGS) -o bin/poe2-trade ./cmd/poe2-trade

build-overlay:
	$(OVERLAY_ENV) go build -trimpath -tags $(WAILS_TAGS) $(OVERLAY_LDFLAGS) -o bin/poe2-overlay ./cmd/poe2-overlay

package-darwin: build-overlay
	chmod +x scripts/package-darwin.sh
	VERSION=$(VERSION) ./scripts/package-darwin.sh
