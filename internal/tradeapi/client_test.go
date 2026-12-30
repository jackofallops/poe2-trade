package tradeapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestSearchAndFetchChunking(t *testing.T) {
	var fetchCalls atomic.Int32

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("User-Agent") == "" {
			t.Errorf("missing User-Agent header")
		}

		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/trade2/search/poe2/Standard":
			w.Header().Set("X-Rate-Limit-Policy", "trade-search-request-limit")
			w.Header().Set("X-Rate-Limit-Rules", "Ip")
			w.Header().Set("X-Rate-Limit-Ip", "5:10:60")
			w.Header().Set("X-Rate-Limit-Ip-State", "1:10:0")
			_ = json.NewEncoder(w).Encode(SearchResponse{
				ID:     "abc123",
				Result: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"},
				Total:  12,
			})

		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/trade2/fetch/"):
			fetchCalls.Add(1)
			idsPart := strings.TrimPrefix(r.URL.Path, "/api/trade2/fetch/")
			ids := strings.Split(idsPart, ",")
			if len(ids) > MaxFetchBatch {
				t.Errorf("batch exceeded %d IDs: got %d", MaxFetchBatch, len(ids))
			}
			var out FetchResponse
			for _, id := range ids {
				out.Result = append(out.Result, ListingResult{
					ID: id,
					Listing: ListingInfo{
						Price: &ListingPrice{Amount: 5, Currency: "exalted"},
					},
				})
			}
			_ = json.NewEncoder(w).Encode(out)

		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL))
	sr, err := client.Search(context.Background(), "Standard", &SearchRequest{
		Query: SearchQuery{Status: StatusOption{Option: "online"}},
		Sort:  map[string]string{"price": "asc"},
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if sr.ID != "abc123" || len(sr.Result) != 12 {
		t.Fatalf("unexpected search response: %+v", sr)
	}

	listings, err := client.Fetch(context.Background(), sr.ID, sr.Result)
	if err != nil {
		t.Fatalf("Fetch failed: %v", err)
	}
	if len(listings) != 12 {
		t.Fatalf("expected 12 listings, got %d", len(listings))
	}
	if fetchCalls.Load() != 2 {
		t.Fatalf("expected 2 chunked fetch calls, got %d", fetchCalls.Load())
	}
}

func TestUnmarshalPolymorphicOnlineStatusAndModText(t *testing.T) {
	raw := `{
		"result": [
			{
				"id": "offline-async",
				"listing": {
					"method": "securable",
					"account": {"name": "Seller1", "online": false}
				},
				"item": {
					"typeLine": "Divine Orb",
					"explicitMods": [{"description": "Randomises numeric values"}]
				}
			},
			{
				"id": "online-seller",
				"listing": {
					"account": {"name": "Seller2", "online": {"league": "Conquerors of Wraeclast", "status": "afk"}}
				},
				"item": {
					"typeLine": "Sapphire Ring",
					"explicitMods": ["+92 to maximum Life"]
				}
			}
		]
	}`

	var resp FetchResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if len(resp.Result) != 2 {
		t.Fatalf("expected 2 results, got %d", len(resp.Result))
	}
	if resp.Result[0].Listing.Account.Online == nil || resp.Result[0].Listing.Account.Online.Online {
		t.Errorf("expected offline seller Online=false, got %+v", resp.Result[0].Listing.Account.Online)
	}
	if !resp.Result[1].Listing.Account.Online.Online || resp.Result[1].Listing.Account.Online.Status != "afk" {
		t.Errorf("expected online afk seller, got %+v", resp.Result[1].Listing.Account.Online)
	}
}

func TestTravelToHideoutEndpoint(t *testing.T) {
	var gotToken, gotCookie, gotXRW string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/trade2/whisper" {
			http.NotFound(w, r)
			return
		}
		gotXRW = r.Header.Get("X-Requested-With")
		if c, err := r.Cookie("POESESSID"); err == nil {
			gotCookie = c.Value
		}
		var body struct {
			Token string `json:"token"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotToken = body.Token
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()

	client := NewClient(WithBaseURL(srv.URL), WithSessionID("sess123"))
	if err := client.TravelToHideout(context.Background(), "jwt-hideout-token"); err != nil {
		t.Fatalf("TravelToHideout failed: %v", err)
	}
	if gotToken != "jwt-hideout-token" || gotCookie != "sess123" || gotXRW != "XMLHttpRequest" {
		t.Errorf("unexpected whisper request: token=%q cookie=%q xrw=%q", gotToken, gotCookie, gotXRW)
	}
}
