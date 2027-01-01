package overlay

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/jackofallops/poe2-trade/internal/config"
	"github.com/jackofallops/poe2-trade/internal/currency"
	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/logwatch"
	"github.com/jackofallops/poe2-trade/internal/matcher"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
	"github.com/jackofallops/poe2-trade/internal/version"
)

// ModOption is a single toggleable modifier row shown in the Price Check UI.
type ModOption struct {
	StatID   string   `json:"stat_id"`
	Kind     string   `json:"kind"`
	Text     string   `json:"text"`
	Value    *float64 `json:"value,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Enabled  bool     `json:"enabled"`
	IsPseudo bool     `json:"is_pseudo"`
	Matched  bool     `json:"matched"`
}

// ParsedView is returned to the frontend when an item is copied or pasted.
type ParsedView struct {
	RawText   string      `json:"raw_text"`
	Item      *item.Item  `json:"item"`
	TotalDPS  float64     `json:"total_dps,omitempty"`
	PDPS      float64     `json:"pdps,omitempty"`
	EDPS      float64     `json:"edps,omitempty"`
	Mods      []ModOption `json:"mods"`
}

// FilterInput represents a user-selected mod filter from the UI.
type FilterInput struct {
	StatID  string   `json:"stat_id"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Enabled bool     `json:"enabled"`
}

// CheckRequest is sent by the UI to run a live trade2 search.
type CheckRequest struct {
	RawText          string        `json:"raw_text"`
	League           string        `json:"league"`
	Status           string        `json:"status"`
	IncludeItemLevel bool          `json:"include_item_level"`
	IncludeQuality   bool          `json:"include_quality"`
	MinSockets         int           `json:"min_sockets"`
	MinDPS             float64       `json:"min_dps"`
	MaxDPS             float64       `json:"max_dps,omitempty"`
	MinWaystoneIIR     int           `json:"min_waystone_iir"`
	MaxWaystoneIIR     int           `json:"max_waystone_iir,omitempty"`
	MinWaystoneDrop    int           `json:"min_waystone_drop"`
	MaxWaystoneDrop    int           `json:"max_waystone_drop,omitempty"`
	MinWaystonePack    int           `json:"min_waystone_pack"`
	MaxWaystonePack    int           `json:"max_waystone_pack,omitempty"`
	MinWaystoneRevives int           `json:"min_waystone_revives"`
	MaxWaystoneRevives int           `json:"max_waystone_revives,omitempty"`
	MinMonsterEff      int           `json:"min_monster_eff"`
	MaxMonsterEff      int           `json:"max_monster_eff,omitempty"`
	MinMonsterRarity   int           `json:"min_monster_rarity"`
	MaxMonsterRarity   int           `json:"max_monster_rarity,omitempty"`
	CorruptedMode      string        `json:"corrupted_mode"` // "any", "true", "false"
	Limit            int           `json:"limit,omitempty"`
	Filters          []FilterInput `json:"filters"`
}

// PlatformHooks provides OS-specific in-game overlay window elevation, visibility,
// global hotkey registration (Cmd+E on macOS, Alt+E on Windows/Linux), and synthetic copy.
type PlatformHooks struct {
	HotkeyLabel          string
	CopyLabel            string
	Elevate              func(enabled bool)
	SetAutoHide          func(enabled bool)
	ShowFullUI           func(width, height int)
	ShowQuickQuote       func(width, height int)
	Hide                 func()
	IsVisible            func() bool
	RegisterHotkey       func(onTrigger func()) bool
	SendCopy             func(useCmd bool)
	HasAccessibility     func() bool
	ClipboardChangeCount func() int64
}

// InstantCurrencyQuote provides an immediate 0ms price quote from the <=15m Currency Exchange RateTable.
type InstantCurrencyQuote struct {
	ExaltEach  float64 `json:"exalt_each"`
	DivineEach float64 `json:"divine_each,omitempty"`
	ChaosEach  float64 `json:"chaos_each,omitempty"`
	StackSize  int     `json:"stack_size,omitempty"`
	UpdatedAt  string  `json:"updated_at,omitempty"`
}

// QuickQuoteEvent is emitted on Cmd+C / Ctrl+C to show the compact informational Quick-Quote HUD.
type QuickQuoteEvent struct {
	View         *ParsedView           `json:"view"`
	InstantQuote *InstantCurrencyQuote `json:"instant_quote,omitempty"`
}

// TooltipProp is a single property line in a hovered listing's PoE 2 tooltip.
type TooltipProp struct {
	Name      string `json:"name"`
	Value     string `json:"value,omitempty"`
	Augmented bool   `json:"augmented,omitempty"`
}

// ItemTooltip holds full in-game-style item details for hovering a search result row.
type ItemTooltip struct {
	Icon           string        `json:"icon,omitempty"`
	Name           string        `json:"name,omitempty"`
	TypeLine       string        `json:"type_line"`
	Rarity         string        `json:"rarity"`
	ILvl           int           `json:"ilvl,omitempty"`
	Sockets        int           `json:"sockets,omitempty"`
	Corrupted      bool          `json:"corrupted,omitempty"`
	Unidentified   bool          `json:"unidentified,omitempty"`
	Properties     []TooltipProp `json:"properties,omitempty"`
	Requirements   []string      `json:"requirements,omitempty"`
	EnchantMods    []string      `json:"enchant_mods,omitempty"`
	RuneMods       []string      `json:"rune_mods,omitempty"`
	ImplicitMods   []string      `json:"implicit_mods,omitempty"`
	FracturedMods  []string      `json:"fractured_mods,omitempty"`
	ExplicitMods   []string      `json:"explicit_mods,omitempty"`
	DesecratedMods []string      `json:"desecrated_mods,omitempty"`
	FlavourText    []string      `json:"flavour_text,omitempty"`
}

// ListingRow is a formatted listing displayed in the UI.
type ListingRow struct {
	ID            string       `json:"id"`
	PriceText     string       `json:"price_text"`
	NormExalt     float64      `json:"norm_exalt,omitempty"`
	ItemName      string       `json:"item_name"`
	Seller        string       `json:"seller"`
	Age           string       `json:"age"`
	Whisper       string       `json:"whisper,omitempty"`
	Method        string       `json:"method,omitempty"`
	Fee           int          `json:"fee,omitempty"`
	InstantBuyout bool         `json:"instant_buyout,omitempty"`
	HideoutToken  string       `json:"hideout_token,omitempty"`
	Tooltip       *ItemTooltip `json:"tooltip,omitempty"`
}

// DebugTrace captures the exact sent and received payloads for a price check.
type DebugTrace struct {
	League         string                   `json:"league"`
	RawClipboard   string                   `json:"raw_clipboard"`
	ParsedItem     *item.Item               `json:"parsed_item"`
	RequestPayload *tradeapi.SearchRequest  `json:"request_payload"`
	SearchResponse *tradeapi.SearchResponse `json:"search_response,omitempty"`
	FetchedRaw     []tradeapi.ListingResult `json:"fetched_raw,omitempty"`
}

// CheckResponse is returned by SearchItem to the UI.
type CheckResponse struct {
	Total          int                   `json:"total"`
	TradeURL       string                `json:"trade_url"`
	Summary        currency.PriceSummary `json:"summary"`
	ChaosRate      float64               `json:"chaos_rate,omitempty"`
	RatesUpdatedAt string                `json:"rates_updated_at,omitempty"`
	Listings       []ListingRow          `json:"listings"`
	Debug          *DebugTrace           `json:"debug,omitempty"`
}

// RateRow is a friendly currency pair row for the Currency Rates tab.
type RateRow struct {
	Base        string  `json:"base"`
	Quote       string  `json:"quote"`
	Ratio       float64 `json:"ratio"`
	VolumeBase  int64   `json:"volume_base"`
	VolumeQuote int64   `json:"volume_quote"`
}

// AppStatus is pushed to the UI when metadata & rates finish initializing.
type AppStatus struct {
	Version        string            `json:"version"`
	Leagues        []tradeapi.League `json:"leagues"`
	Config         config.Config     `json:"config"`
	DivineRate     float64           `json:"divine_rate"`
	ChaosRate      float64           `json:"chaos_rate"`
	RatesUpdatedAt string            `json:"rates_updated_at,omitempty"`
	StatCount      int               `json:"stat_count"`
	LogActive      bool              `json:"log_active"`
	ClipActive     bool              `json:"clip_active"`
	HotkeyActive   bool              `json:"hotkey_active"`
	HotkeyLabel    string            `json:"hotkey_label"`
	CopyLabel      string            `json:"copy_label"`
	NeedsAccess    bool              `json:"needs_accessibility"`
}

const (
	ratesMaxAge      = 15 * time.Minute
	fullUIWidth      = 680
	fullUIHeight     = 740
	quickQuoteWidth  = 336
	quickQuoteHeight = 224
)

// Service exposes the Go core engine to the Wails v3 frontend.
type Service struct {
	mu             sync.RWMutex
	app            *application.App
	win            *application.WebviewWindow
	ctx            context.Context
	bgCancel       context.CancelFunc
	logCancel    context.CancelFunc
	cfg          config.Config
	cfgPath      string
	client         *tradeapi.Client
	currencyClient *currency.Client
	cache          *tradeapi.DataCache
	leagues      []tradeapi.League
	statIndex    *matcher.Index
	statCount    int
	nameResolver   *currency.NameResolver
	rateTables     map[string]*currency.RateTable
	digest         *currency.DigestResponse
	ratesFetchedAt time.Time
	clip         *ClipboardWatcher
	hooks        PlatformHooks
	logActive    bool
	clipActive   bool
	hotkeyActive bool
	lastLoadedRaw string
}

// NewService creates a new overlay Service.
func NewService(hooks PlatformHooks) *Service {
	cfg, _ := config.Load("")
	cache, _ := tradeapi.NewDataCache("", tradeapi.DefaultCacheTTL)
	return &Service{
		cfg:            cfg,
		cache:          cache,
		client:         buildClient(cfg),
		currencyClient: currency.NewClient("", os.Getenv("POE2_USER_AGENT")),
		nameResolver:   currency.NewNameResolver(nil),
		rateTables:     make(map[string]*currency.RateTable),
		hooks:          hooks,
	}
}

func buildClient(cfg config.Config) *tradeapi.Client {
	opts := []tradeapi.Option{}
	sess := cfg.SessionID
	if sess == "" {
		sess = os.Getenv("POE2_SESSID")
	}
	if sess != "" {
		opts = append(opts, tradeapi.WithSessionID(sess))
	}
	if ua := os.Getenv("POE2_USER_AGENT"); ua != "" {
		opts = append(opts, tradeapi.WithUserAgent(ua))
	}
	return tradeapi.NewClient(opts...)
}

// SetApp attaches the Wails v3 application and main window handles.
func (s *Service) SetApp(app *application.App, win *application.WebviewWindow) {
	s.mu.Lock()
	s.app = app
	s.win = win
	s.mu.Unlock()
}

// ServiceStartup is called by Wails v3 when the application starts.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	s.mu.Lock()
	s.ctx = ctx
	bgCtx, cancel := context.WithCancel(ctx)
	s.bgCancel = cancel
	alwaysOnTop := s.cfg.AlwaysOnTop
	autoHide := s.cfg.AutoHideOnBlur
	win := s.win
	s.mu.Unlock()

	if s.hooks.SetAutoHide != nil {
		s.hooks.SetAutoHide(autoHide)
	}
	if alwaysOnTop {
		if win != nil {
			win.SetAlwaysOnTop(true)
		}
		if s.hooks.Elevate != nil {
			s.hooks.Elevate(true)
		}
	}

	// Start cross-platform clipboard watcher
	if cw, err := NewClipboardWatcher(); err == nil {
		s.mu.Lock()
		s.clip = cw
		s.clipActive = true
		s.mu.Unlock()
		log.Printf("[poe2-trade-overlay] clipboard watcher active")
		go cw.Watch(bgCtx, s.hooks.ClipboardChangeCount, s.handleClipboardQuickQuote)
	} else {
		log.Printf("[poe2-trade-overlay] clipboard watcher init failed: %v", err)
	}

	// Register global price-check hotkey (Cmd+E on macOS, Alt+E on Windows/Linux)
	if s.hooks.RegisterHotkey != nil {
		if ok := s.hooks.RegisterHotkey(func() { go s.handlePriceCheckHotkey() }); ok {
			s.mu.Lock()
			s.hotkeyActive = true
			s.mu.Unlock()
			log.Printf("[poe2-trade-overlay] global hotkey %s registered", s.hooks.HotkeyLabel)
		} else {
			log.Printf("[poe2-trade-overlay] failed to register global hotkey %s", s.hooks.HotkeyLabel)
		}
	}
	if s.hooks.HasAccessibility != nil {
		trusted := s.hooks.HasAccessibility()
		log.Printf("[poe2-trade-overlay] macOS Accessibility trusted=%v", trusted)
		if !trusted {
			exe, _ := os.Executable()
			if strings.Contains(exe, ".app/Contents/MacOS/") {
				log.Printf("[poe2-trade-overlay] For %s auto-copy: enable poe2-trade.app in System Settings -> Privacy & Security -> Accessibility (if already listed from an older build, remove it with '-' and re-add with '+')", s.hooks.HotkeyLabel)
			} else {
				log.Printf("[poe2-trade-overlay] Running from terminal (%s): macOS grants Accessibility to your terminal app (Terminal/iTerm/Warp/VS Code), not bare binaries. Enable your terminal app in System Settings -> Privacy & Security -> Accessibility, or build and launch dist/poe2-trade.app via 'make package-darwin'", exe)
			}
		}
	}

	// Start Client.txt tailer if a valid path is configured/detected
	s.restartLogWatcher()

	// Load/sync GGG metadata and live currency rates in background
	go s.initMetadata(bgCtx, false)

	// Keep currency exchange rates <= 15 minutes old automatically
	go s.runRateRefreshLoop(bgCtx)
	return nil
}

func (s *Service) runRateRefreshLoop(ctx context.Context) {
	ticker := time.NewTicker(ratesMaxAge)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refreshCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
			if err := s.refreshRates(refreshCtx); err == nil {
				s.emitStatus()
			}
			cancel()
		}
	}
}

func (s *Service) refreshRates(ctx context.Context) error {
	cc := s.currencyClient
	if cc == nil {
		cc = currency.NewClient("", os.Getenv("POE2_USER_AGENT"))
	}
	digest, err := cc.GetLatestDigest(ctx)
	if err != nil {
		return err
	}
	if digest == nil {
		return fmt.Errorf("empty currency digest")
	}
	s.mu.Lock()
	s.digest = digest
	s.ratesFetchedAt = time.Now()
	s.rateTables = make(map[string]*currency.RateTable)
	s.mu.Unlock()
	return nil
}

func (s *Service) ensureFreshRates(ctx context.Context) {
	s.mu.RLock()
	fresh := s.digest != nil && time.Since(s.ratesFetchedAt) < ratesMaxAge
	s.mu.RUnlock()
	if fresh {
		return
	}
	refreshCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	if err := s.refreshRates(refreshCtx); err == nil {
		s.emitStatus()
	}
}

// ServiceShutdown is called by Wails v3 on exit.
func (s *Service) ServiceShutdown() error {
	s.mu.Lock()
	if s.logCancel != nil {
		s.logCancel()
	}
	if s.bgCancel != nil {
		s.bgCancel()
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) initMetadata(ctx context.Context, force bool) {
	if s.cache != nil {
		if bundle, err := s.cache.LoadCoreOrFetch(ctx, s.client, force); err == nil {
			idx := matcher.NewIndex(bundle.Stats)
			resolver := currency.NewNameResolver(bundle.Static)
			statCount := 0
			for _, g := range bundle.Stats {
				statCount += len(g.Entries)
			}

			s.mu.Lock()
			s.leagues = bundle.Leagues
			s.statIndex = idx
			s.statCount = statCount
			s.nameResolver = resolver
			if s.cfg.League == "" && len(bundle.Leagues) > 0 {
				s.cfg.League = pickCurrentLeague(bundle.Leagues)
			}
			s.mu.Unlock()
		}
	}

	// Fetch latest Currency Exchange digest
	_ = s.refreshRates(ctx)

	s.emitStatus()
}

func (s *Service) emitStatus() {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil {
		app.Event.Emit("status:ready", s.GetStatus())
	}
}

// handleClipboardQuickQuote runs on Cmd+C / Ctrl+C to show the compact, purely informational Quick-Quote HUD.
func (s *Service) handleClipboardQuickQuote(raw string) {
	view, err := s.ParseItemText(raw)
	if err != nil {
		log.Printf("[poe2-trade-overlay] clipboard item parse failed: %v", err)
		return
	}
	log.Printf("[poe2-trade-overlay] quick-quote: %s (%s | %s)", view.Item.BaseType, view.Item.Rarity, view.Item.ItemClass)

	ev := QuickQuoteEvent{
		View:         view,
		InstantQuote: s.lookupInstantCurrencyQuote(view.Item),
	}

	s.mu.RLock()
	app := s.app
	win := s.win
	showQQ := s.hooks.ShowQuickQuote
	s.mu.RUnlock()

	// Emit Quick-Quote payload BEFORE revealing the window so the WebView updates
	// the title/price cleanly without flashing the previous item.
	if app != nil {
		app.Event.Emit("clipboard:quickquote", ev)
	}
	if showQQ != nil {
		showQQ(quickQuoteWidth, quickQuoteHeight)
	} else if win != nil {
		win.SetSize(quickQuoteWidth, quickQuoteHeight)
		win.Show()
	}
}

// lookupInstantCurrencyQuote resolves a Currency item directly from the <=15m local RateTable (0ms, no search API call).
func (s *Service) lookupInstantCurrencyQuote(it *item.Item) *InstantCurrencyQuote {
	if it == nil || it.Rarity != item.RarityCurrency {
		return nil
	}
	s.mu.Lock()
	rt := s.rateTableLocked(s.cfg.League)
	resolver := s.nameResolver
	updatedAt := ""
	if !s.ratesFetchedAt.IsZero() {
		updatedAt = s.ratesFetchedAt.Format(time.RFC3339)
	}
	s.mu.Unlock()
	if rt == nil {
		return nil
	}

	// Match BaseType (e.g. "Divine Orb", "Chaos Orb", "Exalted Orb") to canonical currency ID.
	canonID := matchCurrencyDisplayName(it.BaseType, resolver)
	if canonID == "" {
		return nil
	}
	exEach, ok := rt.Convert(1, canonID)
	if !ok || exEach <= 0 {
		return nil
	}
	q := &InstantCurrencyQuote{
		ExaltEach: exEach,
		StackSize: it.StackSize,
		UpdatedAt: updatedAt,
	}
	if divRate, ok := rt.Convert(1, "divine"); ok && divRate > 0 {
		q.DivineEach = exEach / divRate
	}
	if chaosRate, ok := rt.Convert(1, "chaos"); ok && chaosRate > 0 {
		q.ChaosEach = exEach / chaosRate
	}
	return q
}

func matchCurrencyDisplayName(baseType string, resolver *currency.NameResolver) string {
	want := strings.ToLower(strings.TrimSpace(baseType))
	if want == "" {
		return ""
	}
	candidates := []string{
		"divine", "exalted", "chaos", "alch", "regal", "annul", "vaal", "chance",
		"mirror", "artificers", "transmute", "aug", "scrap", "whetstone", "bauble", "gcp",
		"fracturing-orb", "hinekoras-lock", "wisdom",
		"greater-exalted-orb", "perfect-exalted-orb", "greater-chaos-orb", "perfect-chaos-orb",
		"greater-regal-orb", "perfect-regal-orb",
	}
	for _, id := range candidates {
		if strings.ToLower(resolver.Display(id)) == want {
			return id
		}
	}
	return ""
}

func (s *Service) showFullUIWithItem(view *ParsedView) {
	if view != nil {
		s.mu.Lock()
		s.lastLoadedRaw = strings.TrimSpace(view.RawText)
		s.mu.Unlock()
	}

	s.mu.RLock()
	app := s.app
	win := s.win
	showFull := s.hooks.ShowFullUI
	s.mu.RUnlock()

	if showFull != nil {
		showFull(fullUIWidth, fullUIHeight)
	} else if win != nil {
		win.SetSize(fullUIWidth, fullUIHeight)
		win.SetPosition(16, 16)
		win.Show()
	}
	if app != nil {
		if view != nil {
			app.Event.Emit("clipboard:item", view)
		} else {
			app.Event.Emit("ui:mode", "full")
		}
	}
}

// handlePriceCheckHotkey runs when the user presses Cmd+E (macOS) or Alt+E (Windows/Linux).
// It opens the Full UI at top-left, capturing any hovered item first without triggering Quick-Quote.
func (s *Service) handlePriceCheckHotkey() {
	log.Printf("[poe2-trade-overlay] hotkey %s triggered (full UI)", s.hooks.HotkeyLabel)
	s.mu.RLock()
	clip := s.clip
	sendCopy := s.hooks.SendCopy
	hasAccess := s.hooks.HasAccessibility
	s.mu.RUnlock()

	if clip != nil {
		prev := clip.Read()
		canSendCopy := sendCopy != nil && (hasAccess == nil || hasAccess())

		var captured string
		if canSendCopy {
			clip.SetSuppressAll(true)
			sentinel := "__poe2_trade_probe__"
			clip.Write(sentinel)

			for _, useCmd := range []bool{false, true} {
				sendCopy(useCmd)
				deadline := time.Now().Add(180 * time.Millisecond)
				for time.Now().Before(deadline) {
					time.Sleep(20 * time.Millisecond)
					cur := clip.Read()
					if cur != "" && cur != sentinel {
						captured = cur
						break
					}
				}
				if captured != "" {
					break
				}
			}

			if captured != "" && looksLikePoE2Item(captured) {
				// Prevent the 1s macOS clipboard ticker from re-firing Quick-Quote on this item.
				clip.SuppressNext(captured)
				clip.SetSuppressAll(false)
				if view, err := s.ParseItemText(captured); err == nil {
					s.showFullUIWithItem(view)
					return
				}
			}
			if prev != "" && prev != sentinel {
				clip.Write(prev)
			}
			clip.SetSuppressAll(false)
		} else if os.Getenv("POE2_DEBUG") == "1" {
			log.Printf("[DEBUG] %s cannot auto-copy (Accessibility not granted); checking existing clipboard", s.hooks.HotkeyLabel)
		}

		// Fallback: if the clipboard already holds a NEW PoE 2 item (e.g. user pressed Ctrl+C
		// or Accessibility isn't granted yet), load and search it directly in Full UI.
		// Avoid re-searching the exact same item over and over when Accessibility blocks auto-copy.
		if prev != "" && looksLikePoE2Item(prev) {
			s.mu.RLock()
			alreadyLoaded := strings.TrimSpace(prev) == s.lastLoadedRaw
			s.mu.RUnlock()
			if !alreadyLoaded {
				if view, err := s.ParseItemText(prev); err == nil {
					s.showFullUIWithItem(view)
					return
				}
			}
		}
	}

	// Open Full UI at top-left (retaining any previously loaded item).
	s.showFullUIWithItem(nil)
}

// ShowOverlay brings the Full UI window to the front at top-left.
func (s *Service) ShowOverlay() {
	s.showFullUIWithItem(nil)
}

// NotifyVersionMismatch alerts the UI when a different binary version was launched
// while this instance was already running.
func (s *Service) NotifyVersionMismatch(launchedVersion string) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil {
		msg := fmt.Sprintf("Version v%s was launched while v%s is still running. Quit this instance and relaunch to use the new version.", launchedVersion, version.Version)
		app.Event.Emit("app:notice", msg)
	}
}

// QuitApp cleanly terminates the overlay application.
func (s *Service) QuitApp() {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil {
		app.Quit()
	}
}

// HideOverlay hides the overlay window back behind the game (bound to Esc in the UI).
func (s *Service) HideOverlay() {
	s.mu.RLock()
	win := s.win
	hideFn := s.hooks.Hide
	s.mu.RUnlock()
	if hideFn != nil {
		hideFn()
	} else if win != nil {
		win.Hide()
	}
}

func (s *Service) restartLogWatcher() {
	s.mu.Lock()
	if s.logCancel != nil {
		s.logCancel()
		s.logCancel = nil
	}
	s.logActive = false
	ctx := s.ctx
	logPath := s.cfg.LogPath
	s.mu.Unlock()

	if ctx == nil || logPath == "" {
		return
	}
	if _, err := os.Stat(logPath); err != nil {
		return
	}

	logCtx, cancel := context.WithCancel(ctx)
	s.mu.Lock()
	s.logCancel = cancel
	s.logActive = true
	s.mu.Unlock()

	events := make(chan logwatch.Event, 32)
	tailer := logwatch.NewTailer(logPath, logwatch.TailOptions{})
	go func() {
		_ = tailer.Run(logCtx, events)
	}()
	go func() {
		for {
			select {
			case <-logCtx.Done():
				return
			case ev := <-events:
				s.mu.RLock()
				app := s.app
				s.mu.RUnlock()
				if app != nil {
					app.Event.Emit("trade:event", ev)
				}
			}
		}
	}()
}

// GetStatus returns current app state, leagues, settings, and live Divine ratio.
func (s *Service) GetStatus() AppStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var divRate, chaosRate float64
	if rt := s.rateTableLocked(s.cfg.League); rt != nil {
		if v, ok := rt.Convert(1, "divine"); ok {
			divRate = v
		}
		if v, ok := rt.Convert(1, "chaos"); ok {
			chaosRate = v
		}
	}

	updatedAt := ""
	if !s.ratesFetchedAt.IsZero() {
		updatedAt = s.ratesFetchedAt.Format(time.RFC3339)
	}

	needsAccess := false
	if s.hooks.HasAccessibility != nil && !s.hooks.HasAccessibility() {
		needsAccess = true
	}

	return AppStatus{
		Version:        version.Version,
		Leagues:        s.leagues,
		Config:         s.cfg,
		DivineRate:     divRate,
		ChaosRate:      chaosRate,
		RatesUpdatedAt: updatedAt,
		StatCount:      s.statCount,
		LogActive:      s.logActive,
		ClipActive:     s.clipActive,
		HotkeyActive:   s.hotkeyActive,
		HotkeyLabel:    s.hooks.HotkeyLabel,
		CopyLabel:      s.hooks.CopyLabel,
		NeedsAccess:    needsAccess,
	}
}

func (s *Service) rateTableLocked(league string) *currency.RateTable {
	if s.digest == nil {
		return nil
	}
	if rt, ok := s.rateTables[league]; ok {
		return rt
	}
	rates := currency.ExtractRates(s.digest, league)
	rt := currency.NewRateTable(rates, "exalted")
	s.rateTables[league] = rt
	return rt
}

// SaveConfig persists updated user settings and applies live changes.
func (s *Service) SaveConfig(cfg config.Config) error {
	if cfg.ResultLimit <= 0 {
		cfg.ResultLimit = 10
	}
	if cfg.Status == "" {
		cfg.Status = "available"
	}
	if err := config.Save(s.cfgPath, cfg); err != nil {
		return err
	}

	s.mu.Lock()
	prevLog := s.cfg.LogPath
	prevSess := s.cfg.SessionID
	s.cfg = cfg
	win := s.win
	if prevSess != cfg.SessionID {
		s.client = buildClient(cfg)
	}
	s.mu.Unlock()

	if s.hooks.SetAutoHide != nil {
		s.hooks.SetAutoHide(cfg.AutoHideOnBlur)
	}
	if win != nil {
		win.SetAlwaysOnTop(cfg.AlwaysOnTop)
	}
	if s.hooks.Elevate != nil {
		s.hooks.Elevate(cfg.AlwaysOnTop)
	}
	if prevLog != cfg.LogPath {
		s.restartLogWatcher()
	}
	s.emitStatus()
	return nil
}

// SetAlwaysOnTop toggles the overlay's always-on-top state immediately.
func (s *Service) SetAlwaysOnTop(enabled bool) error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()
	cfg.AlwaysOnTop = enabled
	return s.SaveConfig(cfg)
}

// SyncMetadata force-refreshes cached GGG trade2 metadata and currency rates.
func (s *Service) SyncMetadata() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	s.initMetadata(ctx, true)
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fmt.Sprintf("Synced %d leagues and %d stats", len(s.leagues), s.statCount), nil
}

// GetRates returns top live Currency Exchange pairs for the given league (refreshing if > 15m old).
func (s *Service) GetRates(league string, limit int) ([]RateRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	s.ensureFreshRates(ctx)

	s.mu.RLock()
	digest := s.digest
	resolver := s.nameResolver
	if league == "" {
		league = s.cfg.League
	}
	s.mu.RUnlock()

	if digest == nil {
		return nil, fmt.Errorf("failed to fetch live currency exchange rates")
	}

	rates := currency.ExtractRates(digest, league)
	sort.Slice(rates, func(i, j int) bool {
		return rates[i].VolumeQuote > rates[j].VolumeQuote
	})
	if limit > 0 && len(rates) > limit {
		rates = rates[:limit]
	}

	rows := make([]RateRow, 0, len(rates))
	for _, r := range rates {
		rows = append(rows, RateRow{
			Base:        resolver.Display(r.Base),
			Quote:       resolver.Display(r.Quote),
			Ratio:       r.Ratio,
			VolumeBase:  r.VolumeBase,
			VolumeQuote: r.VolumeQuote,
		})
	}
	return rows, nil
}

// ParseItemText parses raw PoE 2 clipboard text and builds toggleable UI mod rows.
func (s *Service) ParseItemText(raw string) (*ParsedView, error) {
	parsed, err := item.Parse(raw)
	if err != nil {
		return nil, err
	}

	s.mu.RLock()
	idx := s.statIndex
	tol := s.cfg.RollTolerance
	preferPseudo := s.cfg.PreferPseudo
	s.mu.RUnlock()

	var matched []matcher.MatchedMod
	if idx != nil {
		matched = idx.MatchItem(parsed)
	}
	pseudos := matcher.SynthesizePseudoStats(parsed)

	replaced := map[int]bool{}
	var modRows []ModOption

	for _, ps := range pseudos {
		if ps.StatID == matcher.PseudoTotalRes {
			continue
		}
		val := ps.Value
		var minPtr *float64
		if tol > 0 && val > 0 {
			m := math.Floor(val * tol)
			minPtr = &m
		}
		enabled := preferPseudo && (parsed.Rarity == item.RarityRare || parsed.Rarity == item.RarityMagic)
		if enabled {
			for _, srcIdx := range ps.SourceIndices {
				replaced[srcIdx] = true
			}
		}
		modRows = append(modRows, ModOption{
			StatID:   ps.StatID,
			Kind:     "pseudo",
			Text:     ps.Text,
			Value:    &val,
			Min:      minPtr,
			Enabled:  enabled,
			IsPseudo: true,
			Matched:  true,
		})
	}

	for i, m := range matched {
		var valPtr, minPtr *float64
		if len(m.Mod.Values) > 0 {
			var sum float64
			for _, v := range m.Mod.Values {
				sum += v
			}
			avg := sum / float64(len(m.Mod.Values))
			valPtr = &avg
			if tol > 0 && avg > 0 {
				mv := math.Floor(avg * tol)
				minPtr = &mv
			}
		}
		isWaystone := parsed.Waystone != nil || strings.EqualFold(parsed.ItemClass, "Waystones")
		enabled := m.Matched && !replaced[i] && !isWaystone && (parsed.Rarity == item.RarityRare || parsed.Rarity == item.RarityMagic)
		modRows = append(modRows, ModOption{
			StatID:  m.StatID,
			Kind:    string(m.Mod.Kind),
			Text:    m.Mod.Text,
			Value:   valPtr,
			Min:     minPtr,
			Enabled: enabled,
			Matched: m.Matched,
		})
	}

	view := &ParsedView{
		RawText: raw,
		Item:    parsed,
		Mods:    modRows,
	}
	if parsed.Weapon != nil {
		view.TotalDPS = parsed.Weapon.TotalDPS()
		view.PDPS = parsed.Weapon.PDPS()
		view.EDPS = parsed.Weapon.EDPS()
	}
	return view, nil
}

// SearchItem executes a live trade2 search using the user's selected mod filters.
func (s *Service) SearchItem(req CheckRequest) (*CheckResponse, error) {
	parsed, err := item.Parse(req.RawText)
	if err != nil {
		log.Printf("[poe2-trade-overlay] search parse error: %v", err)
		return nil, err
	}

	s.mu.RLock()
	client := s.client
	league := req.League
	if league == "" {
		league = s.cfg.League
	}
	status := req.Status
	if status == "" {
		status = s.cfg.Status
	}
	// SearchItem also supports a compact limit override (e.g. 3 for Quick-Quote).
	limit := s.cfg.ResultLimit
	if req.Limit > 0 {
		limit = req.Limit
	}
	if limit <= 0 {
		limit = 10
	}
	debugMode := s.cfg.DebugMode || os.Getenv("POE2_DEBUG") == "1"
	s.mu.RUnlock()

	query := matcher.BuildQuery(parsed, nil, matcher.QueryOptions{
		Status:             status,
		IncludeItemLevel:   req.IncludeItemLevel,
		IncludeQuality:     req.IncludeQuality,
		MinSockets:         req.MinSockets,
		MinDPS:             req.MinDPS,
		MaxDPS:             req.MaxDPS,
		MinWaystoneIIR:     req.MinWaystoneIIR,
		MaxWaystoneIIR:     req.MaxWaystoneIIR,
		MinWaystoneDrop:    req.MinWaystoneDrop,
		MaxWaystoneDrop:    req.MaxWaystoneDrop,
		MinWaystonePack:    req.MinWaystonePack,
		MaxWaystonePack:    req.MaxWaystonePack,
		MinWaystoneRevives: req.MinWaystoneRevives,
		MaxWaystoneRevives: req.MaxWaystoneRevives,
		MinMonsterEff:      req.MinMonsterEff,
		MaxMonsterEff:      req.MaxMonsterEff,
		MinMonsterRarity:   req.MinMonsterRarity,
		MaxMonsterRarity:   req.MaxMonsterRarity,
		CorruptedMode:      req.CorruptedMode,
	})

	// Apply explicit user-selected filters from the UI (must be non-nil slice so JSON marshals as [] not null)
	statFilters := make([]tradeapi.StatFilter, 0, len(req.Filters))
	for _, f := range req.Filters {
		if !f.Enabled || f.StatID == "" {
			continue
		}
		sf := tradeapi.StatFilter{ID: f.StatID}
		if f.Min != nil || f.Max != nil {
			sf.Value = &tradeapi.MinMax{Min: f.Min, Max: f.Max}
		}
		statFilters = append(statFilters, sf)
	}
	query.Query.Stats = []tradeapi.StatFilterOp{{Type: "and", Filters: statFilters}}

	trace := &DebugTrace{
		League:         league,
		RawClipboard:   req.RawText,
		ParsedItem:     parsed,
		RequestPayload: query,
	}

	if debugMode {
		if b, err := json.MarshalIndent(query, "", "  "); err == nil {
			log.Printf("[DEBUG] POST /api/trade2/search/poe2/%s\n%s", league, string(b))
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// Guarantee currency rates are <= 15m old while searching.
	ratesDone := make(chan struct{})
	go func() {
		s.ensureFreshRates(ctx)
		close(ratesDone)
	}()

	sr, err := client.Search(ctx, league, query)
	if err != nil {
		log.Printf("[poe2-trade-overlay] search API error (league=%q item=%q): %v", league, parsed.BaseType, err)
		return nil, err
	}
	trace.SearchResponse = sr

	resp := &CheckResponse{
		Total:    sr.Total,
		TradeURL: client.TradeURL(league, sr.ID),
		Listings: []ListingRow{},
	}
	if debugMode {
		resp.Debug = trace
		log.Printf("[DEBUG] Search response: id=%s total=%d results=%d", sr.ID, sr.Total, len(sr.Result))
	}
	if len(sr.Result) == 0 {
		return resp, nil
	}

	ids := sr.Result
	if len(ids) > limit {
		ids = ids[:limit]
	}

	listings, err := client.Fetch(ctx, sr.ID, ids)
	if err != nil {
		log.Printf("[poe2-trade-overlay] fetch API error (league=%q item=%q): %v", league, parsed.BaseType, err)
		return nil, err
	}
	trace.FetchedRaw = listings
	if debugMode {
		if b, err := json.MarshalIndent(listings, "", "  "); err == nil {
			log.Printf("[DEBUG] Fetched %d listings:\n%s", len(listings), string(b))
		}
	}

	<-ratesDone
	s.mu.Lock()
	rt := s.rateTableLocked(league)
	updatedAt := ""
	if !s.ratesFetchedAt.IsZero() {
		updatedAt = s.ratesFetchedAt.Format(time.RFC3339)
	}
	s.mu.Unlock()

	resp.Summary = currency.SummarizePrices(listings, rt)
	resp.RatesUpdatedAt = updatedAt
	if rt != nil {
		if v, ok := rt.Convert(1, "chaos"); ok {
			resp.ChaosRate = v
		}
	}
	for _, l := range listings {
		priceStr := "unpriced"
		var norm float64
		if l.Listing.Price != nil {
			priceStr = fmt.Sprintf("%s %s", formatAmount(l.Listing.Price.Amount), l.Listing.Price.Currency)
			if rt != nil {
				if v, ok := rt.Convert(l.Listing.Price.Amount, l.Listing.Price.Currency); ok {
					norm = v
				}
			}
		}
		seller := l.Listing.Account.LastCharacterName
		if seller == "" {
			seller = l.Listing.Account.Name
		}
		resp.Listings = append(resp.Listings, ListingRow{
			ID:            l.ID,
			PriceText:     priceStr,
			NormExalt:     norm,
			ItemName:      strings.TrimSpace(l.Item.Name + " " + l.Item.TypeLine),
			Seller:        seller,
			Age:           formatAge(time.Since(l.Listing.Indexed)),
			Whisper:       l.Listing.Whisper,
			Method:        l.Listing.Method,
			Fee:           l.Listing.Fee,
			InstantBuyout: l.Listing.HideoutToken != "" || l.Listing.Fee > 0,
			HideoutToken:  l.Listing.HideoutToken,
			Tooltip:       buildItemTooltip(l.Item),
		})
	}

	return resp, nil
}

// CopyText copies text (e.g. a trade whisper) to the OS clipboard.
func (s *Service) CopyText(text string) {
	s.mu.RLock()
	clip := s.clip
	s.mu.RUnlock()
	if clip != nil {
		clip.Write(text)
	}
}

// OpenURL opens a URL in the user's default system browser.
func (s *Service) OpenURL(rawURL string) {
	s.mu.RLock()
	app := s.app
	s.mu.RUnlock()
	if app != nil && rawURL != "" {
		_ = app.Browser.OpenURL(rawURL)
	}
}

// TravelToHideout triggers direct in-game hideout travel when POESESSID and hideout_token
// are available; otherwise opens the trade search URL in the browser as a fallback.
func (s *Service) TravelToHideout(hideoutToken, fallbackURL string) (string, error) {
	s.mu.RLock()
	client := s.client
	autoHide := s.cfg.AutoHideOnBlur
	s.mu.RUnlock()

	if hideoutToken != "" && client.HasSession() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := client.TravelToHideout(ctx, hideoutToken); err != nil {
			return "", err
		}
		if autoHide {
			s.HideOverlay()
		}
		return "Traveling to seller's hideout...", nil
	}

	if fallbackURL != "" {
		s.OpenURL(fallbackURL)
		return "Opened on trade site — add POESESSID in Settings for 1-click Travel to Hideout", nil
	}
	return "", fmt.Errorf("POESESSID is required in Settings for direct Travel to Hideout")
}

func buildItemTooltip(li tradeapi.ListedItem) *ItemTooltip {
	rarity := li.Rarity
	if rarity == "" {
		switch li.FrameType {
		case 0:
			rarity = "Normal"
		case 1:
			rarity = "Magic"
		case 2:
			rarity = "Rare"
		case 3:
			rarity = "Unique"
		case 4:
			rarity = "Gem"
		case 5:
			rarity = "Currency"
		default:
			rarity = "Normal"
		}
	}

	unid := li.Identified != nil && !*li.Identified

	toStrings := func(mods []tradeapi.ModText) []string {
		if len(mods) == 0 {
			return nil
		}
		out := make([]string, 0, len(mods))
		for _, m := range mods {
			if s := strings.TrimSpace(string(m)); s != "" {
				out = append(out, s)
			}
		}
		return out
	}

	var props []TooltipProp
	for _, p := range li.Properties {
		name := tradeapi.CleanPoE2Markup(strings.TrimSpace(p.Name))
		if name == "" {
			continue
		}
		if len(p.Values) == 0 {
			props = append(props, TooltipProp{Name: name})
			continue
		}
		var vals []string
		aug := false
		for _, v := range p.Values {
			if len(v) > 0 {
				if s, ok := v[0].(string); ok && s != "" {
					vals = append(vals, s)
				}
			}
			if len(v) > 1 {
				if n, ok := v[1].(float64); ok && n > 0 {
					aug = true
				}
			}
		}
		props = append(props, TooltipProp{
			Name:      name,
			Value:     strings.Join(vals, ", "),
			Augmented: aug,
		})
	}

	var reqs []string
	for _, r := range li.Requirements {
		name := tradeapi.CleanPoE2Markup(strings.TrimSpace(r.Name))
		if len(r.Values) > 0 && len(r.Values[0]) > 0 {
			if s, ok := r.Values[0][0].(string); ok && s != "" {
				reqs = append(reqs, fmt.Sprintf("%s %s", name, s))
			}
		}
	}

	return &ItemTooltip{
		Icon:           li.Icon,
		Name:           li.Name,
		TypeLine:       li.TypeLine,
		Rarity:         rarity,
		ILvl:           li.ILvl,
		Sockets:        len(li.Sockets),
		Corrupted:      li.Corrupted,
		Unidentified:   unid,
		Properties:     props,
		Requirements:   reqs,
		EnchantMods:    toStrings(li.EnchantMods),
		RuneMods:       toStrings(li.RuneMods),
		ImplicitMods:   toStrings(li.ImplicitMods),
		FracturedMods:  toStrings(li.FracturedMods),
		ExplicitMods:   toStrings(li.ExplicitMods),
		DesecratedMods: toStrings(li.DesecratedMods),
		FlavourText:    li.FlavourText,
	}
}

func formatAmount(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatAge(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// pickCurrentLeague prefers the active softcore challenge league (first non-Standard/non-Hardcore league).
func pickCurrentLeague(leagues []tradeapi.League) string {
	for _, l := range leagues {
		id := strings.TrimSpace(l.ID)
		lower := strings.ToLower(id)
		if id != "" && lower != "standard" && lower != "hardcore" && !strings.HasPrefix(lower, "hc ") {
			return id
		}
	}
	if len(leagues) > 0 {
		return leagues[0].ID
	}
	return "Standard"
}
