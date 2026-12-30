package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/jackofallops/poe2-trade/internal/currency"
	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/logwatch"
	"github.com/jackofallops/poe2-trade/internal/matcher"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
	"github.com/jackofallops/poe2-trade/internal/version"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	if cmd == "watch" {
		if err := runWatch(args); err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	var err error
	switch cmd {
	case "leagues":
		err = runLeagues(ctx)
	case "sync":
		err = runSync(ctx)
	case "rates":
		err = runRates(ctx, args)
	case "parse":
		err = runParse(args)
	case "check":
		err = runCheck(ctx, args)
	case "version", "-v", "--version":
		fmt.Printf("poe2-trade %s\n", version.Version)
		return
	case "-h", "--help", "help":
		printUsage()
		return
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", cmd)
		printUsage()
		os.Exit(1)
	}

	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`poe2-trade — Cross-platform Path of Exile 2 trade CLI

Usage:
  poe2-trade leagues                 List active PoE 2 leagues
  poe2-trade sync                    Fetch and cache GGG trade2 metadata (leagues, stats, items, static)
  poe2-trade rates [flags]           Fetch live Currency Exchange rates from web.poecdn.com
  poe2-trade parse [flags]           Parse PoE 2 clipboard item text (stdin or --file)
  poe2-trade check [flags]           Price-check a PoE 2 item (stdin or --file)
  poe2-trade watch [flags]           Tail PoE 2 Client.txt for live trade whispers & area events

Environment:
  POE2_SESSID                        Optional POESESSID cookie for account-scoped rate limits
  POE2_USER_AGENT                    Optional custom User-Agent header`)
}

func newTradeClient() *tradeapi.Client {
	opts := []tradeapi.Option{}
	if sess := os.Getenv("POE2_SESSID"); sess != "" {
		opts = append(opts, tradeapi.WithSessionID(sess))
	}
	if ua := os.Getenv("POE2_USER_AGENT"); ua != "" {
		opts = append(opts, tradeapi.WithUserAgent(ua))
	}
	return tradeapi.NewClient(opts...)
}

func loadNameResolver() *currency.NameResolver {
	cache, err := tradeapi.NewDataCache("", tradeapi.DefaultCacheTTL)
	if err != nil {
		return currency.NewNameResolver(nil)
	}
	groups, _ := cache.LoadStaticFromDisk()
	return currency.NewNameResolver(groups)
}

func runLeagues(ctx context.Context) error {
	client := newTradeClient()
	leagues, err := client.GetLeagues(ctx)
	if err != nil {
		return err
	}
	for _, l := range leagues {
		fmt.Printf("%-30s (realm=%s)\n", l.ID, l.Realm)
	}
	return nil
}

func runSync(ctx context.Context) error {
	cache, err := tradeapi.NewDataCache("", tradeapi.DefaultCacheTTL)
	if err != nil {
		return err
	}
	client := newTradeClient()
	bundle, err := cache.LoadOrFetch(ctx, client, true)
	if err != nil {
		return err
	}
	statCount := 0
	for _, g := range bundle.Stats {
		statCount += len(g.Entries)
	}
	fmt.Printf("Synced PoE 2 trade metadata to %s\n", cache.Dir())
	fmt.Printf("  Leagues: %d | Stat groups: %d (%d stats) | Item groups: %d | Static groups: %d\n",
		len(bundle.Leagues), len(bundle.Stats), statCount, len(bundle.Items), len(bundle.Static))
	return nil
}

func runRates(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("rates", flag.ExitOnError)
	league := fs.String("league", "Standard", "League name filter (empty for all)")
	limit := fs.Int("limit", 20, "Maximum pairs to display")
	_ = fs.Parse(args)

	client := currency.NewClient("", os.Getenv("POE2_USER_AGENT"))
	digest, err := client.GetLatestDigest(ctx)
	if err != nil {
		return err
	}

	rates := currency.ExtractRates(digest, *league)
	sort.Slice(rates, func(i, j int) bool {
		return rates[i].VolumeQuote > rates[j].VolumeQuote
	})

	if len(rates) == 0 {
		fmt.Printf("No currency exchange markets found for league %q.\n", *league)
		return nil
	}

	if *limit > 0 && len(rates) > *limit {
		rates = rates[:*limit]
	}

	resolver := loadNameResolver()
	fmt.Printf("PoE 2 Currency Exchange Rates (league=%q, next_change_id=%d):\n", *league, digest.NextChangeID)
	for _, r := range rates {
		fmt.Printf("  1 %-28s = %8.2f %-26s (vol: %d / %d)\n",
			resolver.Display(r.Base), r.Ratio, resolver.Display(r.Quote), r.VolumeBase, r.VolumeQuote)
	}
	return nil
}

func runParse(args []string) error {
	fs := flag.NewFlagSet("parse", flag.ExitOnError)
	filePath := fs.String("file", "", "Path to file containing PoE 2 item clipboard text (defaults to stdin)")
	_ = fs.Parse(args)

	raw, err := readInput(*filePath)
	if err != nil {
		return err
	}

	parsed, err := item.Parse(raw)
	if err != nil {
		return err
	}

	output := struct {
		Item        *item.Item           `json:"item"`
		MatchedMods []matcher.MatchedMod `json:"matched_mods,omitempty"`
		PseudoStats []matcher.PseudoStat `json:"pseudo_stats,omitempty"`
	}{
		Item:        parsed,
		PseudoStats: matcher.SynthesizePseudoStats(parsed),
	}

	if cache, err := tradeapi.NewDataCache("", tradeapi.DefaultCacheTTL); err == nil {
		if stats, err := cache.LoadStatsFromDisk(); err == nil {
			idx := matcher.NewIndex(stats)
			output.MatchedMods = idx.MatchItem(parsed)
		}
	}

	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(output)
}

func runCheck(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("check", flag.ExitOnError)
	filePath := fs.String("file", "", "Path to file containing PoE 2 item clipboard text (defaults to stdin)")
	league := fs.String("league", "Standard", "PoE 2 league name")
	status := fs.String("status", "online", "Listing status: online, securable, available, any")
	tolerance := fs.Float64("tolerance", 0.85, "Min-roll scaling factor for mod values (0 to disable)")
	preferPseudo := fs.Bool("pseudo", true, "Synthesize aggregate pseudo-stats (e.g. total elemental resistance)")
	limit := fs.Int("limit", 10, "Maximum listings to fetch and display")
	dryRun := fs.Bool("dry-run", false, "Print generated trade2 JSON query without calling GGG search API")
	_ = fs.Parse(args)

	raw, err := readInput(*filePath)
	if err != nil {
		return err
	}

	parsed, err := item.Parse(raw)
	if err != nil {
		return err
	}

	client := newTradeClient()
	cache, err := tradeapi.NewDataCache("", tradeapi.DefaultCacheTTL)
	if err != nil {
		return err
	}

	var stats []tradeapi.StatGroup
	if *dryRun {
		stats, _ = cache.LoadStatsFromDisk()
	} else {
		bundle, err := cache.LoadOrFetch(ctx, client, false)
		if err != nil {
			return fmt.Errorf("load trade metadata: %w", err)
		}
		stats = bundle.Stats
	}

	var matched []matcher.MatchedMod
	if len(stats) > 0 {
		idx := matcher.NewIndex(stats)
		matched = idx.MatchItem(parsed)
	}
	pseudos := matcher.SynthesizePseudoStats(parsed)

	query := matcher.BuildQuery(parsed, matched, matcher.QueryOptions{
		Status:        *status,
		RollTolerance: *tolerance,
		PreferPseudo:  *preferPseudo,
	})

	title := parsed.BaseType
	if parsed.Name != "" {
		title = parsed.Name + " — " + parsed.BaseType
	}
	fmt.Printf("Item: %s [%s | %s]\n", title, parsed.Rarity, parsed.ItemClass)
	if parsed.Weapon != nil && parsed.Weapon.TotalDPS() > 0 {
		fmt.Printf("DPS:  %.1f total (%.1f pDPS / %.1f eDPS)\n",
			parsed.Weapon.TotalDPS(), parsed.Weapon.PDPS(), parsed.Weapon.EDPS())
	}
	for _, m := range matched {
		mark := "x"
		if m.Matched {
			mark = "+"
		}
		fmt.Printf("  [%s] %-10s %s", mark, m.Mod.Kind, m.Mod.Text)
		if m.Matched {
			fmt.Printf("  -> %s", m.StatID)
		}
		fmt.Println()
	}
	if len(pseudos) > 0 {
		for _, ps := range pseudos {
			fmt.Printf("  [~] %-10s %s  -> %s\n", "pseudo", ps.Text, ps.StatID)
		}
	}

	if *dryRun {
		fmt.Println("\nGenerated trade2 query (--dry-run):")
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(query)
	}

	// Fetch live currency rates in parallel for price normalization.
	rateCh := make(chan *currency.RateTable, 1)
	go func() {
		cc := currency.NewClient("", os.Getenv("POE2_USER_AGENT"))
		if digest, err := cc.GetLatestDigest(ctx); err == nil {
			rates := currency.ExtractRates(digest, *league)
			rateCh <- currency.NewRateTable(rates, "exalted")
			return
		}
		rateCh <- nil
	}()

	sr, err := client.Search(ctx, *league, query)
	if err != nil {
		return err
	}

	fmt.Printf("\nFound %d matching listings — %s\n", sr.Total, client.TradeURL(*league, sr.ID))
	if len(sr.Result) == 0 {
		return nil
	}

	ids := sr.Result
	if *limit > 0 && len(ids) > *limit {
		ids = ids[:*limit]
	}

	listings, err := client.Fetch(ctx, sr.ID, ids)
	if err != nil {
		return err
	}

	rt := <-rateCh
	if summary := currency.SummarizePrices(listings, rt); summary.Count > 0 {
		if summary.DivineRate > 0 {
			fmt.Printf("Estimate (n=%d): min %.1f ex | median %.1f ex (%.2f div) | mean %.1f ex  [1 div = %.0f ex]\n",
				summary.Count, summary.Min, summary.Median, summary.Median/summary.DivineRate, summary.Mean, summary.DivineRate)
		} else {
			fmt.Printf("Estimate (n=%d): min %.1f ex | median %.1f ex | mean %.1f ex\n",
				summary.Count, summary.Min, summary.Median, summary.Mean)
		}
	}

	for i, l := range listings {
		priceStr := "unpriced"
		if l.Listing.Price != nil {
			priceStr = fmt.Sprintf("%s %s", strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", l.Listing.Price.Amount), "0"), "."), l.Listing.Price.Currency)
			if rt != nil && currency.CanonicalID(l.Listing.Price.Currency) != rt.Anchor() {
				if norm, ok := rt.Convert(l.Listing.Price.Amount, l.Listing.Price.Currency); ok {
					priceStr = fmt.Sprintf("%s (~%.0f ex)", priceStr, norm)
				}
			}
		}
		age := time.Since(l.Listing.Indexed).Truncate(time.Minute)
		seller := l.Listing.Account.LastCharacterName
		if seller == "" {
			seller = l.Listing.Account.Name
		}
		itemLabel := strings.TrimSpace(l.Item.Name + " " + l.Item.TypeLine)
		fmt.Printf("  %2d. %-24s | %-28s | %-18s | %s ago\n", i+1, priceStr, itemLabel, seller, age)
	}

	return nil
}

func runWatch(args []string) error {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	logPath := fs.String("log", "", "Path to PoE 2 Client.txt (auto-detected if empty)")
	fromStart := fs.Bool("from-start", false, "Read existing log from beginning instead of tailing new lines")
	_ = fs.Parse(args)

	target := *logPath
	if target == "" {
		target = logwatch.DetectLogPath()
	}
	if target == "" {
		return fmt.Errorf("could not auto-detect Client.txt; pass --log /path/to/Client.txt")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	events := make(chan logwatch.Event, 32)
	tailer := logwatch.NewTailer(target, logwatch.TailOptions{FromStart: *fromStart})

	errCh := make(chan error, 1)
	go func() {
		errCh <- tailer.Run(ctx, events)
	}()

	fmt.Printf("Watching %s (Ctrl+C to stop)...\n", target)
	for {
		select {
		case ev := <-events:
			ts := ev.Timestamp.Format("15:04:05")
			switch ev.Kind {
			case logwatch.EventTradeWhisperIn:
				fmt.Printf("[%s] BUYER  %-18s wants %q for %.2g %s (tab %q, %d,%d)\n",
					ts, ev.Player, ev.Trade.ItemName, ev.Trade.Price, ev.Trade.Currency,
					ev.Trade.StashTab, ev.Trade.Left, ev.Trade.Top)
			case logwatch.EventTradeWhisperOut:
				fmt.Printf("[%s] OFFER  %-18s for %q (%.2g %s)\n",
					ts, ev.Player, ev.Trade.ItemName, ev.Trade.Price, ev.Trade.Currency)
			case logwatch.EventAreaEntered:
				fmt.Printf("[%s] AREA   %s\n", ts, ev.Area)
			case logwatch.EventPlayerJoined:
				fmt.Printf("[%s] JOIN   %s\n", ts, ev.Player)
			case logwatch.EventPlayerLeft:
				fmt.Printf("[%s] LEAVE  %s\n", ts, ev.Player)
			default:
				fmt.Printf("[%s] %s %-18s: %s\n", ts, ev.Kind, ev.Player, ev.Message)
			}
		case err := <-errCh:
			if err == context.Canceled {
				return nil
			}
			return err
		}
	}
}

func readInput(filePath string) (string, error) {
	if filePath != "" {
		b, err := os.ReadFile(filePath)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	b, err := io.ReadAll(os.Stdin)
	if err != nil {
		return "", err
	}
	return string(b), nil
}
