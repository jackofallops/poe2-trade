.PHONY: test run build build-cli build-overlay package-darwin

WAILS_TAGS := desktop,production

test:
	go test -v ./...

run: build-overlay
	./bin/poe2-overlay

build: build-cli build-overlay

build-cli:
	go build -o bin/poe2-trade ./cmd/poe2-trade

build-overlay:
	go build -tags $(WAILS_TAGS) -o bin/poe2-overlay ./cmd/poe2-overlay

package-darwin: build-overlay
	chmod +x scripts/package-darwin.sh
	./scripts/package-darwin.sh
