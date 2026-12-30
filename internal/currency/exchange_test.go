package currency

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

func TestCurrencyExchangeDigestAndRates(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/currency-exchange/poe2" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(DigestResponse{
			NextChangeID: 1735488000,
			Markets: []MarketEntry{
				{
					League:       "Standard",
					MarketID:     "divine|exalted",
					VolumeTraded: map[string]int64{"divine": 100, "exalted": 12000},
				},
				{
					League:       "Standard",
					MarketID:     "chaos|exalted",
					VolumeTraded: map[string]int64{"chaos": 500, "exalted": 1500},
				},
				{
					League:       "Hardcore",
					MarketID:     "divine|exalted",
					VolumeTraded: map[string]int64{"divine": 10, "exalted": 900},
				},
			},
		})
	}))
	defer srv.Close()

	client := NewClient(srv.URL, "test-agent")
	digest, err := client.GetDigest(context.Background(), 0)
	if err != nil {
		t.Fatalf("GetDigest failed: %v", err)
	}

	rates := ExtractRates(digest, "Standard")
	if len(rates) != 2 {
		t.Fatalf("expected 2 Standard rates, got %d", len(rates))
	}

	table := NewRateTable(rates, "exalted")
	val, ok := table.Convert(2, "divine")
	if !ok || math.Abs(val-240.0) > 0.01 {
		t.Fatalf("expected 2 divine = 240 exalted, got %v (ok=%v)", val, ok)
	}
	val, ok = table.Convert(10, "chaos")
	if !ok || math.Abs(val-30.0) > 0.01 {
		t.Fatalf("expected 10 chaos = 30 exalted, got %v (ok=%v)", val, ok)
	}
}

func TestMetadataCanonicalizationAndPriceSummary(t *testing.T) {
	rates := []PairRate{
		{
			League:      "Conquerors of Wraeclast",
			Base:        "Metadata/Items/Currency/CurrencyModValues",
			Quote:       "Metadata/Items/Currency/CurrencyAddModToRare",
			Ratio:       350,
			VolumeBase:  100,
			VolumeQuote: 35000,
		},
		{
			League:      "Conquerors of Wraeclast",
			Base:        "Metadata/Items/Currency/CurrencyRerollRare",
			Quote:       "Metadata/Items/Currency/CurrencyAddModToRare",
			Ratio:       25,
			VolumeBase:  1000,
			VolumeQuote: 25000,
		},
	}

	resolver := NewNameResolver(nil)
	if got := resolver.Display("Metadata/Items/Currency/CurrencyModValues"); got != "Divine Orb" {
		t.Errorf("expected Divine Orb, got %q", got)
	}

	rt := NewRateTable(rates, "exalted")
	listings := []tradeapi.ListingResult{
		{Listing: tradeapi.ListingInfo{Price: &tradeapi.ListingPrice{Amount: 20, Currency: "exalted"}}},
		{Listing: tradeapi.ListingInfo{Price: &tradeapi.ListingPrice{Amount: 2, Currency: "chaos"}}},     // 50 ex
		{Listing: tradeapi.ListingInfo{Price: &tradeapi.ListingPrice{Amount: 1, Currency: "divine"}}},    // 350 ex
	}

	sum := SummarizePrices(listings, rt)
	if sum.Count != 3 || sum.Min != 20 || sum.Median != 50 || math.Abs(sum.Mean-140) > 0.01 || sum.DivineRate != 350 {
		t.Fatalf("unexpected price summary: %+v", sum)
	}
}
