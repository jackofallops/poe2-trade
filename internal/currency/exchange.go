package currency

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

const DefaultCDNBaseURL = "https://web.poecdn.com"

// DigestResponse models the JSON returned by GET /api/currency-exchange/poe2[/{id}].
type DigestResponse struct {
	NextChangeID int64         `json:"next_change_id"`
	Markets      []MarketEntry `json:"markets"`
}

// MarketEntry represents a single currency pair market in a league.
type MarketEntry struct {
	League       string           `json:"league"`
	MarketID     string           `json:"market_id"` // e.g. "divine|exalted"
	VolumeTraded map[string]int64 `json:"volume_traded"`
	LowestStock  map[string]int64 `json:"lowest_stock"`
	HighestStock map[string]int64 `json:"highest_stock"`
	LowestRatio  map[string]int64 `json:"lowest_ratio"`
	HighestRatio map[string]int64 `json:"highest_ratio"`
}

// PairRate represents a derived exchange rate for a currency pair in a league.
type PairRate struct {
	League       string
	Base         string // e.g. "divine"
	Quote        string // e.g. "exalted"
	Ratio        float64 // units of Quote per 1 unit of Base
	VolumeBase   int64
	VolumeQuote  int64
}

// Client fetches official PoE 2 Currency Exchange digests from GGG's public CDN.
type Client struct {
	baseURL    string
	userAgent  string
	httpClient *http.Client
}

// NewClient creates a Currency Exchange CDN client with pooled HTTP/2 keep-alive connections.
func NewClient(baseURL, userAgent string) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = DefaultCDNBaseURL
	}
	if strings.TrimSpace(userAgent) == "" {
		userAgent = "poe2-trade/0.1.0 (https://github.com/jackofallops/poe2-trade)"
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = 8
	transport.MaxIdleConnsPerHost = 4
	transport.IdleConnTimeout = 90 * time.Second
	transport.ForceAttemptHTTP2 = true

	return &Client{
		baseURL:   strings.TrimRight(baseURL, "/"),
		userAgent: userAgent,
		httpClient: &http.Client{
			Timeout:   15 * time.Second,
			Transport: transport,
		},
	}
}

// GetDigest fetches the PoE 2 currency exchange digest for a specific hourly Unix timestamp.
// Pass id=0 to fetch the default/initial window.
func (c *Client) GetDigest(ctx context.Context, id int64) (*DigestResponse, error) {
	path := "/api/currency-exchange/poe2"
	if id > 0 {
		path = fmt.Sprintf("%s/%d", path, id)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("currency-exchange %s returned HTTP %d", path, resp.StatusCode)
	}

	var out DigestResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode currency-exchange digest: %w", err)
	}
	return &out, nil
}

// GetLatestDigest fetches the most recent non-empty hourly PoE 2 currency exchange digest,
// checking the last few completed UTC hours.
func (c *Client) GetLatestDigest(ctx context.Context) (*DigestResponse, error) {
	hour := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	var last *DigestResponse
	for i := 0; i < 4; i++ {
		d, err := c.GetDigest(ctx, hour.Add(-time.Duration(i)*time.Hour).Unix())
		if err != nil {
			if i == 3 {
				return nil, err
			}
			continue
		}
		last = d
		if len(d.Markets) > 0 {
			return d, nil
		}
	}
	return last, nil
}

// ShortName strips GGG "Metadata/Items/.../" path prefixes for human-readable display.
func ShortName(id string) string {
	if idx := strings.LastIndex(id, "/"); idx >= 0 && idx+1 < len(id) {
		return id[idx+1:]
	}
	return id
}

// ExtractRates derives exchange rates for the specified league (or all leagues if league == "").
func ExtractRates(digest *DigestResponse, league string) []PairRate {
	if digest == nil {
		return nil
	}
	rates := make([]PairRate, 0, len(digest.Markets))
	for _, m := range digest.Markets {
		if league != "" && !strings.EqualFold(m.League, league) {
			continue
		}
		parts := strings.Split(m.MarketID, "|")
		if len(parts) != 2 {
			continue
		}
		base, quote := parts[0], parts[1]
		volBase := m.VolumeTraded[base]
		volQuote := m.VolumeTraded[quote]

		var ratio float64
		if volBase > 0 && volQuote > 0 {
			ratio = float64(volQuote) / float64(volBase)
		} else if lrBase, lrQuote := m.LowestRatio[base], m.LowestRatio[quote]; lrBase > 0 && lrQuote > 0 {
			ratio = float64(lrQuote) / float64(lrBase)
		}

		rates = append(rates, PairRate{
			League:      m.League,
			Base:        base,
			Quote:       quote,
			Ratio:       ratio,
			VolumeBase:  volBase,
			VolumeQuote: volQuote,
		})
	}
	return rates
}

// RateTable provides quick currency conversion normalized to a target currency (e.g., "exalted").
type RateTable struct {
	anchor string
	toAnchor map[string]float64 // currency -> units of anchor per 1 unit of currency
}

// NewRateTable builds a RateTable anchored to anchorCurrency (e.g. "exalted").
// It normalizes both GGG metadata IDs and trade2 currency IDs automatically.
func NewRateTable(rates []PairRate, anchorCurrency string) *RateTable {
	anchor := CanonicalID(anchorCurrency)
	rt := &RateTable{
		anchor:   anchor,
		toAnchor: map[string]float64{anchor: 1.0},
	}
	bestVol := map[string]int64{}
	for _, r := range rates {
		if r.Ratio <= 0 {
			continue
		}
		base := CanonicalID(r.Base)
		quote := CanonicalID(r.Quote)
		if quote == anchor && r.VolumeQuote >= bestVol[base] {
			rt.toAnchor[base] = r.Ratio
			bestVol[base] = r.VolumeQuote
		} else if base == anchor && r.VolumeBase >= bestVol[quote] {
			rt.toAnchor[quote] = 1.0 / r.Ratio
			bestVol[quote] = r.VolumeBase
		}
	}
	return rt
}

// Convert converts amount of currency into the table's anchor currency.
// Returns (converted, true) if known, or (0, false) otherwise.
func (rt *RateTable) Convert(amount float64, currency string) (float64, bool) {
	if rt == nil {
		return 0, false
	}
	rate, ok := rt.toAnchor[CanonicalID(currency)]
	if !ok {
		return 0, false
	}
	return amount * rate, true
}

// Anchor returns the anchor currency ID (e.g. "exalted").
func (rt *RateTable) Anchor() string {
	if rt == nil {
		return ""
	}
	return rt.anchor
}

// PriceSummary aggregates normalized listing prices in the anchor currency.
type PriceSummary struct {
	Anchor       string
	Count        int
	Min          float64
	Median       float64
	Mean         float64
	DivineRate   float64 // units of Anchor per 1 Divine (0 if unknown)
}

// SummarizePrices computes min, median, and mean normalized prices across fetched listings.
func SummarizePrices(listings []tradeapi.ListingResult, rt *RateTable) PriceSummary {
	if rt == nil {
		return PriceSummary{}
	}
	vals := make([]float64, 0, len(listings))
	var sum float64
	for _, l := range listings {
		if l.Listing.Price == nil || l.Listing.Price.Amount <= 0 {
			continue
		}
		if v, ok := rt.Convert(l.Listing.Price.Amount, l.Listing.Price.Currency); ok {
			vals = append(vals, v)
			sum += v
		}
	}
	summary := PriceSummary{
		Anchor: rt.Anchor(),
		Count:  len(vals),
	}
	if divRate, ok := rt.Convert(1, "divine"); ok {
		summary.DivineRate = divRate
	}
	if len(vals) == 0 {
		return summary
	}

	sort.Float64s(vals)
	summary.Min = vals[0]
	summary.Mean = sum / float64(len(vals))
	mid := len(vals) / 2
	if len(vals)%2 == 0 {
		summary.Median = (vals[mid-1] + vals[mid]) / 2.0
	} else {
		summary.Median = vals[mid]
	}
	return summary
}
