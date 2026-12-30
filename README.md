# poe2-trade

A cross-platform (macOS, Windows, Linux) Path of Exile 2 trade & price-checking tool written in Go.

## Architecture

- **Pure Go Core (`internal/`)**: GGG API communication, dynamic rate limiting, clipboard item parsing, stat matching & pseudo-stat synthesis, currency exchange rates, `Client.txt` log watcher, and persistent settings.
- **Desktop Overlay (`cmd/poe2-overlay`)**: Cross-platform Wails v2 native WebView app (~10 MB single Go binary, zero Node/npm build step) with live `Ctrl+C` clipboard watching, toggleable mod filters, Currency Exchange rates, and `Client.txt` trade whisper feed.
- **CLI (`cmd/poe2-trade`)**: Command-line interface for syncing trade metadata, checking live currency rates, parsing clipboard items, running live price checks, and tailing `Client.txt`.

## Official APIs Used

- **PoE 2 Trade API (`https://www.pathofexile.com/api/trade2/...`)**:
  - `GET /data/leagues`, `/data/stats`, `/data/items`, `/data/static` (cached locally)
  - `POST /search/poe2/{league}` & `GET /fetch/{ids}?query={id}`
  - Dynamic `X-Rate-Limit-*` header tracking to stay safely within GGG rate limits.
- **PoE 2 Currency Exchange CDN API (`https://web.poecdn.com/api/currency-exchange/poe2`)**:
  - Public hourly digests of live currency exchange pairs and volumes.

## Quick Start

```bash
# Run unit tests
go test ./...

# Launch the cross-platform desktop overlay (macOS, Windows, Linux)
make run
# or directly:
go run -tags desktop,production ./cmd/poe2-overlay

# CLI commands:
go run ./cmd/poe2-trade leagues
go run ./cmd/poe2-trade sync
go run ./cmd/poe2-trade rates --league "Conquerors of Wraeclast"
pbpaste | go run ./cmd/poe2-trade parse
pbpaste | go run ./cmd/poe2-trade check --league "Conquerors of Wraeclast" --dry-run
pbpaste | go run ./cmd/poe2-trade check --league "Conquerors of Wraeclast"
go run ./cmd/poe2-trade watch
```

Optional environment variables:
- `POE2_SESSID`: Optional `POESESSID` cookie for account-scoped rate limits.
- `POE2_USER_AGENT`: Override the default `User-Agent` header.
