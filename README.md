# poe2-trade

A fast, lightweight, cross-platform (**macOS, Windows, Linux**) Path of Exile 2 trade & price-checking overlay and CLI built with Go and Wails v3 — zero Electron, zero Node.js/npm.

---

## Highlights

- **Starts silently in the System Tray / Menu Bar** — no empty window on launch.
- **Two-tier frameless overlay:**
  - **Quick-Quote HUD (`Ctrl+C`)** — compact, click-through price summary near your cursor with top-3 listings (and 0 ms instant lookup for Currency). Dismisses automatically on your next mouse click or key press.
  - **Full Price Check UI (`Cmd+E` on macOS / `Alt+E` on Windows & Linux)** — interactive top-left overlay with mod toggles, **Broad (±10%)** range search, Waystone `map_filters`, in-game hover tooltips, and 1-click **Travel to Hideout**.
- **Official GGG APIs only:** Uses `/api/trade2/*` for searches/listings/whisper-hideout travel and `web.poecdn.com/api/currency-exchange/poe2` for ≤ 15-minute live exchange rates.

---

## UI & Functionality Guide

### 1. System Tray / Menu Bar
When launched, `poe2-trade-overlay` sits quietly in your macOS menu bar or Windows/Linux system tray:
- **Show Overlay** — opens the Full UI at top-left.
- **Hide Overlay** — hides the overlay back behind the game.
- **Sync GGG Metadata** — forces a refresh of cached leagues, stat definitions, and currency rates.
- **Quit poe2-trade** — cleanly exits the background process.
- **Single-instance guard:** Launching a second copy brings the existing instance forward (and displays a banner if a newer binary version was launched while an older version is still running).

### 2. Quick-Quote HUD (`Ctrl+C`)
Hover any item in Path of Exile 2 and press **`Ctrl+C`**:
- Pops up a compact, **click-through** frameless card right next to your cursor without stealing game focus.
- **Currency fast-path (0 ms):** Currency items (Divine, Chaos, Exalted, Annul, etc.) are priced instantly from the local ≤ 15m Currency Exchange table, including stack totals (`Stack (3×)`), without hitting the search API.
- **Gear, Uniques, Bases & Waystones:** Shows rarity-colored header, item metadata (including Waystone `Tier · IIR · Drop · Pack · Rev`), median/min/avg price in Exalted & Divine, and the **top 3 listings** with age and `Instant` / `Whisper` tags.
- **Dismissal:** Automatically hides on your next mouse button click or key press (moving the mouse does not dismiss it).
- **Promote to Full UI:** Press `Cmd+E` (macOS) or `Alt+E` (Windows/Linux) to expand the item into the Full UI for deeper filtering.

### 3. Full UI (`Cmd+E` / `Alt+E`)
A frameless, PoE 2-styled obsidian & gold overlay anchored to the top-left of your active display (drag the top bar to reposition; click back into the game or press `Esc` to hide):

#### Price Check Tab
- **Item Header & Badges:** Rarity-colored header, Item Class, iLvl, Weapon DPS (`pDPS / eDPS`), Defences (`AR / EV / ES / Block / Spirit`), Waystone stats, and badges for **Sockets**, **Quality**, **Corrupted**, **Unidentified**, **Mirrored**, and **Granted Skills**.
- **Modifiers & Filters Toolbar:**
  - **Broad (±10%)** — one-click toggle that sets `min = -10%` and `max = +10%` around rolled values across modifiers, Waystone `map_filters`, and Weapon DPS, then immediately re-runs the search.
  - **Min iLvl**, **Sockets**, **Quality**, **DPS**, and **Corrupted** (`Any` / `Un-corrupted` / `Corrupted`) toggles.
  - **Open on Trade Site** — opens the exact search query on `pathofexile.com/trade2` in your browser.
- **Waystone `map_filters`:** Locks exact Waystone Tier (`min == max`) and exposes toggleable filters for **Item Rarity** and **Waystone Drop Chance** (auto-checked by default), plus **Pack Size**, **Revives**, **Monster Effectiveness**, and **Monster Rarity**.
- **Smart Mod & Pseudo-Stat Matching:** Automatically synthesizes PoE 2 pseudo-stats (e.g. Total Elemental Resistance), handles inverted polarity mods (`reduced` ↔ `increased`, `less` ↔ `more`), and supports **Normal Crafting Bases** (exact base type + Normal rarity + Min iLvl + Un-corrupted).
- **Listings Table & Authentic Hover Tooltips:**
  - Prominent 3-column **Median / Lowest / Average** banner with Exalted, Divine, and Chaos equivalence and rate freshness.
  - **Hover any listing row** to inspect the listed item's full stats (properties, requirements, sockets, enchants, runes, implicits, fractured/explicit/desecrated mods, corruption, and flavour text) in an authentic PoE 2 tooltip.
  - **Travel to Hideout** (with gold fee badge) for Merchant's Tab / Instant Buyout listings, or **Whisper** (1-click clipboard copy) for standard listings.
- **Debug Inspector:** When **Debug Mode** is enabled in Settings (or `POE2_DEBUG=1` is set), displays an expandable panel with the exact sent search JSON and raw received API responses, plus a 1-click **Copy Debug JSON** button.
- **Manual Item Paste:** Collapsible text box at the bottom for pasting item text manually (handy on pure Wayland or for testing).

#### Currency Rates Tab
- **Quick Currency Converter:** Convert any amount between Divine, Exalted, and Chaos Orbs using live rates (auto-refreshed every 15 minutes).
- **Live Pair Table:** Searchable table of active league currency pairs with exchange ratios and traded volume.

#### Trade Log Tab
- Passively tails Path of Exile 2's `Client.txt` (auto-detected per OS or configurable in Settings) for incoming buyer whispers, outgoing trade offers, and area transitions, with an unread counter badge.

#### Settings Tab
- **Listing Status:** `Online or Instant Buyout` (default), `Online`, `Instant Buyout (Securable)`, or `Any`.
- **Roll Tolerance:** Default `0.85` (scales rolled mod values down for minimum bounds).
- **Max Listings to Fetch:** Default `10` (up to `40`).
- **Client.txt Path** and optional **`POESESSID`** (enables direct 1-click in-game Travel to Hideout and account-scoped rate limits).
- Toggles for **Prefer Pseudo-Stats**, **Auto-Search on Copy**, **Auto-Hide on Blur**, **Always On Top**, and **Debug Mode**.

---

## Platform Comparison & Setup

> **Recommended on all platforms:** Set Path of Exile 2's Display Mode to **Windowed Fullscreen** so the overlay composites cleanly over the game.

| Feature | macOS (Apple Silicon) | Windows (`amd64`) | Linux (`amd64`) |
| :--- | :--- | :--- | :--- |
| **Overlay Binary** | `poe2-trade.app` (`poe2-trade-overlay`) | `poe2-trade-overlay.exe` | `poe2-trade-overlay` |
| **Quick-Quote Hotkey** | `Ctrl+C` *(see note below)* | `Ctrl+C` | `Ctrl+C` |
| **Full UI Hotkey** | `Cmd+E` | `Alt+E` | `Alt+E` (X11 / XWayland) |
| **Auto-Copy on Full UI Hotkey** | Requires Accessibility permission | Works out of the box | Works on X11 (`XTest`); manual copy on Wayland |
| **Quick-Quote Dismissal** | Next mouse click (or key press with Accessibility) | Next mouse click or key press | Next mouse click / `Esc` |
| **Click-Through Quick-Quote** | Native `NSPanel` (`ignoresMouseEvents`) | Native `WS_EX_TRANSPARENT` | Frameless floating window |
| **Runtime Requirement** | Built-in WebKit (macOS 13+) | Built-in WebView2 (Win 10/11) | GTK 4 & WebKitGTK 6.0 |

### macOS (`poe2-trade-darwin-arm64.zip`, Apple Silicon)
1. Unzip and drag **`poe2-trade.app`** into `/Applications`.
2. **First launch (ad-hoc signed):** Right-click `poe2-trade.app` → **Open** → **Open** (or run `xattr -dr com.apple.quarantine /Applications/poe2-trade.app`).
3. **Quick-Quote (`Ctrl+C`):** Works immediately with **zero** extra permissions.
   - *Why `Ctrl+C` instead of `Cmd+C`?* macOS AppKit suppresses `keyUp` events while `Command` is held, which can cause the native macOS PoE 2 client to latch `C` after the first `Cmd+C`. Using **`Ctrl+C`** avoids this macOS quirk completely.
4. **Full UI (`Cmd+E`):**
   - Without Accessibility permission: press `Ctrl+C` on an item first, then `Cmd+E` to open and search it in the Full UI.
   - For **1-press `Cmd+E` auto-copy** (no `Ctrl+C` needed): enable **`poe2-trade.app`** in **System Settings → Privacy & Security → Accessibility**. *(If upgrading from an older ad-hoc build, remove the old entry with `-` and re-add `+`. When running from source via `make run`, enable your terminal app instead.)*

### Windows (`poe2-trade-windows-amd64.zip`)
1. Unzip the archive and double-click **`poe2-trade-overlay.exe`** (starts hidden in the system tray).
2. Hover an item in PoE 2 and press **`Ctrl+C`** for Quick-Quote or **`Alt+E`** for the Full UI.
3. Click anywhere in the game (or press `Esc`) to dismiss.
4. Windows Defender SmartScreen may warn on first run because binaries are unsigned — click **More info → Run anyway**.

### Linux (`poe2-trade-linux-amd64.tar.gz`)
1. Install runtime dependencies if not already present (Debian/Ubuntu example):
   ```bash
   sudo apt-get install -y libgtk-4-1 libwebkitgtk-6.0-4
   ```
2. Extract and run `./poe2-trade-overlay`.
3. **X11 / XWayland:** Both **`Ctrl+C`** (Quick-Quote) and **`Alt+E`** (Full UI auto-copy via `XTest`) work directly.
4. **Pure Wayland:** Global hotkeys and synthetic copy are restricted by Wayland security — use **`Ctrl+C`** (when `wl-clipboard` / Wayland data-control is available) or the **Manual Item Paste** panel in the Full UI.

### Optional: 1-Click "Travel to Hideout"
- Without a session cookie, clicking **Travel to Hideout** opens the search on `pathofexile.com/trade2` in your browser.
- For direct 1-click in-game hideout travel (and account-scoped rate limits), open the **Settings** tab and paste your `POESESSID` cookie from `pathofexile.com`.

---

## CLI Usage (`poe2-trade`)

The headless CLI binary (`poe2-trade` / `poe2-trade.exe`) is included in every release archive and shares the same core engine:

```bash
# List active PoE 2 leagues
poe2-trade leagues

# Sync/refresh cached GGG trade2 metadata
poe2-trade sync

# Show live Currency Exchange rates
poe2-trade rates --league "Conquerors of Wraeclast"

# Parse an item from stdin
pbpaste | poe2-trade parse

# Price-check an item from stdin
pbpaste | poe2-trade check --league "Conquerors of Wraeclast" --limit 5

# Tail Client.txt in the terminal
poe2-trade watch
```

---

## Building from Source

Requires **Go 1.26+** (no Node.js or npm needed; Linux also requires `libgtk-4-dev libwebkitgtk-6.0-dev libx11-dev libxtst-dev pkg-config`):

```bash
# Run unit tests with race detector
make test

# Build and run the desktop overlay (stops any existing instance first)
make run

# Run with verbose sent/received API & clipboard debug logs
POE2_DEBUG=1 make run

# Package macOS .app bundle (dist/poe2-trade.app)
make package-darwin

# Build both CLI and overlay binaries into bin/
make build
```

---

## Creating a Release

Push a semver tag (`v0.3.0`) to trigger [.github/workflows/release.yml](.github/workflows/release.yml), which builds and publishes archives for macOS (`arm64`), Windows (`amd64`), and Linux (`amd64`):

```bash
git tag -a v0.3.0 -m "v0.3.0"
git push origin v0.3.0
```
