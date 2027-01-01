package overlay

import (
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackofallops/poe2-trade/internal/config"
	"github.com/jackofallops/poe2-trade/internal/currency"
	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/matcher"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

func TestParseItemTextBuildsToggleableMods(t *testing.T) {
	svc := &Service{
		cfg: config.Default(),
		statIndex: matcher.NewIndex([]tradeapi.StatGroup{
			{
				ID: "implicit",
				Entries: []tradeapi.StatEntry{
					{ID: "implicit.stat_cold", Text: "+#% to Cold Resistance", Type: "implicit"},
				},
			},
			{
				ID: "explicit",
				Entries: []tradeapi.StatEntry{
					{ID: "explicit.stat_life", Text: "+# to maximum Life", Type: "explicit"},
					{ID: "explicit.stat_fire", Text: "+#% to Fire Resistance", Type: "explicit"},
				},
			},
		}),
	}

	raw := `Item Class: Rings
Rarity: Rare
Viper Coil
Sapphire Ring
--------
Item Level: 80
--------
+28% to Cold Resistance (implicit)
--------
+92 to maximum Life
+35% to Fire Resistance`

	view, err := svc.ParseItemText(raw)
	if err != nil {
		t.Fatalf("ParseItemText failed: %v", err)
	}
	if view.Item.Name != "Viper Coil" {
		t.Fatalf("expected Viper Coil, got %q", view.Item.Name)
	}
	// Expect 1 pseudo (total elemental res, enabled) + 3 individual mods (life enabled, cold/fire disabled because replaced by pseudo)
	if len(view.Mods) != 4 {
		t.Fatalf("expected 4 mod rows, got %d: %+v", len(view.Mods), view.Mods)
	}
	if !view.Mods[0].IsPseudo || !view.Mods[0].Enabled {
		t.Errorf("expected pseudo mod enabled first, got %+v", view.Mods[0])
	}
	if view.Mods[1].Enabled {
		t.Errorf("expected cold res disabled when replaced by pseudo, got %+v", view.Mods[1])
	}
	if !view.Mods[2].Enabled {
		t.Errorf("expected life mod enabled, got %+v", view.Mods[2])
	}
}

func TestLookupInstantCurrencyQuote(t *testing.T) {
	svc := &Service{
		cfg: config.Config{League: "Conquerors of Wraeclast"},
		digest: &currency.DigestResponse{
			Markets: []currency.MarketEntry{
				{
					League:       "Conquerors of Wraeclast",
					MarketID:     "Metadata/Items/Currency/CurrencyModValues|Metadata/Items/Currency/CurrencyAddModToRare",
					VolumeTraded: map[string]int64{"Metadata/Items/Currency/CurrencyModValues": 100, "Metadata/Items/Currency/CurrencyAddModToRare": 36000},
				},
				{
					League:       "Conquerors of Wraeclast",
					MarketID:     "Metadata/Items/Currency/CurrencyRerollRare|Metadata/Items/Currency/CurrencyAddModToRare",
					VolumeTraded: map[string]int64{"Metadata/Items/Currency/CurrencyRerollRare": 1000, "Metadata/Items/Currency/CurrencyAddModToRare": 24000},
				},
			},
		},
		ratesFetchedAt: time.Now(),
		rateTables:     make(map[string]*currency.RateTable),
		nameResolver:   currency.NewNameResolver(nil),
	}

	q := svc.lookupInstantCurrencyQuote(&item.Item{
		Rarity:    item.RarityCurrency,
		BaseType:  "Divine Orb",
		StackSize: 3,
	})
	if q == nil {
		t.Fatalf("expected instant quote for Divine Orb")
	}
	if math.Abs(q.ExaltEach-360) > 0.01 || math.Abs(q.DivineEach-1.0) > 0.01 || math.Abs(q.ChaosEach-15.0) > 0.01 || q.StackSize != 3 {
		t.Errorf("unexpected instant quote: %+v", q)
	}
}

func TestSearchItemPayloads(t *testing.T) {
	var lastQuery tradeapi.SearchRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/api/trade2/search/poe2/") {
			if err := json.NewDecoder(r.Body).Decode(&lastQuery); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(tradeapi.SearchResponse{
				ID:     "qid123",
				Result: []string{"id1"},
				Total:  1,
			})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/trade2/fetch/") {
			_ = json.NewEncoder(w).Encode(tradeapi.FetchResponse{
				Result: []tradeapi.ListingResult{
					{
						ID: "id1",
						Listing: tradeapi.ListingInfo{
							Price: &tradeapi.ListingPrice{Amount: 5, Currency: "exalted"},
						},
						Item: tradeapi.ListedItem{TypeLine: "Test Item"},
					},
				},
			})
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	svc := &Service{
		cfg:            config.Config{League: "Conquerors of Wraeclast", Status: "available", ResultLimit: 10},
		client:         tradeapi.NewClient(tradeapi.WithBaseURL(srv.URL)),
		digest:         &currency.DigestResponse{},
		ratesFetchedAt: time.Now(),
		rateTables:     make(map[string]*currency.RateTable),
		nameResolver:   currency.NewNameResolver(nil),
	}

	// Simulate exact JSON payloads produced by app.js runSearch() & renderQuickQuote().
	cases := []struct {
		name      string
		payloadJS string
		check     func(t *testing.T, q tradeapi.SearchRequest)
	}{
		{
			name: "Unique Ring QuickQuote",
			payloadJS: `{
				"raw_text": "Item Class: Rings\nRarity: Unique\nEvergrasping Ring\nPearl Ring\n--------\nItem Level: 79\n",
				"league": "Conquerors of Wraeclast",
				"status": "available",
				"include_item_level": false,
				"include_quality": false,
				"min_waystone_iir": 0,
				"min_waystone_drop": 0,
				"corrupted_mode": "any",
				"limit": 3,
				"filters": []
			}`,
			check: func(t *testing.T, q tradeapi.SearchRequest) {
				if q.Query.Name != "Evergrasping Ring" || q.Query.Type != "Pearl Ring" {
					t.Errorf("unexpected unique query: %+v", q.Query)
				}
				if q.Query.Filters != nil && q.Query.Filters.MapFilters != nil {
					t.Errorf("non-waystone should not have map_filters: %+v", q.Query.Filters.MapFilters)
				}
			},
		},
		{
			name: "Waystone Full UI with map_filters",
			payloadJS: `{
				"raw_text": "Item Class: Waystones\nRarity: Rare\nPain Gambit\nWaystone (Tier 15)\n--------\nWaystone Tier: 15\nRevives Available: 2\nItem Rarity: +85% (augmented)\nMonster Pack Size: +28% (augmented)\nWaystone Drop Chance: +240% (augmented)\n",
				"league": "Conquerors of Wraeclast",
				"status": "available",
				"include_item_level": false,
				"include_quality": false,
				"min_sockets": 0,
				"min_dps": 0,
				"min_waystone_iir": 72,
				"min_waystone_drop": 204,
				"min_waystone_pack": 23,
				"min_waystone_revives": 2,
				"min_monster_eff": 0,
				"min_monster_rarity": 0,
				"corrupted_mode": "any",
				"filters": []
			}`,
			check: func(t *testing.T, q tradeapi.SearchRequest) {
				if q.Query.Filters == nil || q.Query.Filters.MapFilters == nil {
					t.Fatalf("expected map_filters")
				}
				mf := q.Query.Filters.MapFilters.Filters
				if mf.MapTier == nil || *mf.MapTier.Min != 15 || *mf.MapTier.Max != 15 {
					t.Errorf("expected exact tier 15, got %+v", mf.MapTier)
				}
				if mf.MapIIR == nil || *mf.MapIIR.Min != 72 {
					t.Errorf("expected map_iir >= 72, got %+v", mf.MapIIR)
				}
				if mf.MapBonus == nil || *mf.MapBonus.Min != 204 {
					t.Errorf("expected map_bonus >= 204, got %+v", mf.MapBonus)
				}
				if mf.MapPackSize == nil || *mf.MapPackSize.Min != 23 {
					t.Errorf("expected map_packsize >= 23, got %+v", mf.MapPackSize)
				}
				if mf.MapRevives == nil || *mf.MapRevives.Min != 2 {
					t.Errorf("expected map_revives >= 2, got %+v", mf.MapRevives)
				}
			},
		},
		{
			name: "Broad ±10% search with min and max bounds",
			payloadJS: `{
				"raw_text": "Item Class: Waystones\nRarity: Rare\nPain Gambit\nWaystone (Tier 15)\n--------\nWaystone Tier: 15\nItem Rarity: +100% (augmented)\nWaystone Drop Chance: +200% (augmented)\n",
				"league": "Conquerors of Wraeclast",
				"status": "available",
				"min_waystone_iir": 90,
				"max_waystone_iir": 110,
				"min_waystone_drop": 180,
				"max_waystone_drop": 220,
				"corrupted_mode": "any",
				"filters": [{"stat_id": "explicit.stat_life", "min": 90, "max": 110, "enabled": true}]
			}`,
			check: func(t *testing.T, q tradeapi.SearchRequest) {
				mf := q.Query.Filters.MapFilters.Filters
				if mf.MapIIR == nil || *mf.MapIIR.Min != 90 || mf.MapIIR.Max == nil || *mf.MapIIR.Max != 110 {
					t.Errorf("expected map_iir 90-110, got %+v", mf.MapIIR)
				}
				if mf.MapBonus == nil || *mf.MapBonus.Min != 180 || mf.MapBonus.Max == nil || *mf.MapBonus.Max != 220 {
					t.Errorf("expected map_bonus 180-220, got %+v", mf.MapBonus)
				}
				if len(q.Query.Stats) != 1 || len(q.Query.Stats[0].Filters) != 1 {
					t.Fatalf("expected 1 stat filter, got %+v", q.Query.Stats)
				}
				sf := q.Query.Stats[0].Filters[0]
				if sf.Value == nil || *sf.Value.Min != 90 || sf.Value.Max == nil || *sf.Value.Max != 110 {
					t.Errorf("expected stat filter 90-110, got %+v", sf.Value)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req CheckRequest
			if err := json.Unmarshal([]byte(tc.payloadJS), &req); err != nil {
				t.Fatalf("unmarshal CheckRequest: %v", err)
			}
			resp, err := svc.SearchItem(req)
			if err != nil {
				t.Fatalf("SearchItem failed: %v", err)
			}
			if resp.Total != 1 || len(resp.Listings) != 1 {
				t.Fatalf("unexpected response: %+v", resp)
			}
			tc.check(t, lastQuery)
		})
	}
}
