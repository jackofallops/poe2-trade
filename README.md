# poe2-trade

A fast, lightweight, cross-platform (**macOS, Windows, Linux**) Path of Exile 2 trade & price-checking overlay built in Go + Wails v3.

## Features

- **Instant Price Checking (`Cmd+E` on macOS / `Alt+E` on Windows & Linux, or `Ctrl+C`):** Hover any item in-game to pop up a top-left PoE 2-styled overlay with live market listings, auto-hiding when you click back into the game.
- **Smart Mod & Pseudo-Stat Matching:** Toggle individual mods, edit min rolls, synthesize PoE 2 pseudo-stats (Total Elemental Resistance, Total Attributes, etc.), filter by iLvl, Quality, Sockets, Weapon DPS, Corruption, and exact Waystone Tier.
- **Crafting Base Support:** Normal bases search exact base type + Normal rarity + Min iLvl + Un-corrupted automatically.
- **In-Game Hover Tooltips:** Hover any search result row to inspect its full stats in an authentic PoE 2 tooltip.
- **Travel to Hideout (Instant Buyout):** One-click hideout travel for Merchant's Tab listings (with optional `POESESSID`), plus 1-click whisper copy for standard listings.
- **Live Currency Exchange Rates (≤ 15m fresh):** Powered by GGG's official public CDN (`web.poecdn.com/api/currency-exchange/poe2`), with Exalted / Divine / Chaos price equivalence and a built-in Quick Currency Converter.
- **Client.txt Trade Log:** Passive live feed of incoming/outgoing trade whispers and area transitions.

---

## Download & Install (No Build Required)

Grab the latest archive for your OS from the [Releases](https://github.com/jackofallops/poe2-trade/releases) page.

> **Important (All Platforms):** Set Path of Exile 2's Display Mode to **Windowed Fullscreen** so the overlay can appear on top of the game.

### Windows (`poe2-trade-windows-amd64.zip`)
1. Unzip the archive and double-click **`poe2-trade-overlay.exe`**.
2. In-game, hover over an item and press **`Ctrl+C`** for Quick-Quote or **`Alt+E`** for the Full UI.
3. Click anywhere back in the game (or press **`Esc`**) to hide the overlay.

### macOS (`poe2-trade-darwin-arm64.zip`, Apple Silicon)
1. Unzip and drag **`poe2-trade.app`** into `/Applications`.
2. **First launch:** Because the app is ad-hoc signed, right-click `poe2-trade.app` → **Open** → **Open** (or run `xattr -dr com.apple.quarantine /Applications/poe2-trade.app`).
3. **Enable `Cmd+E` auto-copy:** Grant Accessibility permission to `poe2-trade.app` in **System Settings → Privacy & Security → Accessibility**. *(Without Accessibility, `Ctrl+C` Quick-Quote still works immediately.)*
4. In-game, hover over an item and press **`Ctrl+C`** for Quick-Quote or **`Cmd+E`** for the Full UI.

### Linux (`poe2-trade-linux-amd64.tar.gz`)
1. Extract and run `./poe2-trade-overlay` (requires GTK 4 & WebKitGTK 6.0).
2. On **X11 / XWayland**, press **`Ctrl+C`** for Quick-Quote or **`Alt+E`** for the Full UI. On pure **Wayland**, press **`Ctrl+C`** (or use the Manual Item Paste box).

### Optional: 1-Click "Travel to Hideout"
- Without a session cookie, clicking **Travel to Hideout** opens the search on `pathofexile.com/trade2` in your browser.
- For direct 1-click in-game travel (and account-scoped rate limits), open the **Settings** tab and paste your `POESESSID` cookie from `pathofexile.com`.

---

## Building from Source

Requires Go 1.26+ (no Node.js or npm needed):

```bash
# Run unit tests with race detector
make test

# Build and run the desktop overlay
make run

# Package signed macOS .app bundle (dist/poe2-trade.app)
make package-darwin

# Build CLI + overlay binaries
make build
```

### CLI Usage (`poe2-trade`)
```bash
go run ./cmd/poe2-trade leagues
go run ./cmd/poe2-trade sync
go run ./cmd/poe2-trade rates --league "Conquerors of Wraeclast"
pbpaste | go run ./cmd/poe2-trade parse
pbpaste | go run ./cmd/poe2-trade check --league "Conquerors of Wraeclast"
go run ./cmd/poe2-trade watch
```

---

## Creating a Release

Push a semver tag (`v0.1.0`) to trigger [.github/workflows/release.yml](.github/workflows/release.yml), which automatically builds and publishes archives for macOS (Apple Silicon), Windows (amd64), and Linux (amd64):

```bash
git tag v0.1.0
git push origin v0.1.0
```
