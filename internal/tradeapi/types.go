package tradeapi

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

var (
	rePoE2BracketPipe = regexp.MustCompile(`\[[^\]|]+\|([^\]]+)\]`)
	rePoE2BracketSolo = regexp.MustCompile(`\[([^\]]+)\]`)
)

// CleanPoE2Markup converts PoE 2 inline keyword markup like "[Resistances|Chaos Resistance]"
// or "[Armour]" into clean display text.
func CleanPoE2Markup(s string) string {
	if !strings.ContainsRune(s, '[') {
		return s
	}
	s = rePoE2BracketPipe.ReplaceAllString(s, "$1")
	s = rePoE2BracketSolo.ReplaceAllString(s, "$1")
	return s
}

// ModText unmarshals PoE 2 item mod entries which can be either plain JSON strings
// (e.g. "+92 to maximum Life") or objects (e.g. {"description": "..."} on currency/gear).
type ModText string

func (m *ModText) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		*m = ModText(CleanPoE2Markup(s))
		return nil
	}
	var obj struct {
		Description string `json:"description"`
		Text        string `json:"text"`
	}
	if err := json.Unmarshal(data, &obj); err == nil {
		if obj.Description != "" {
			*m = ModText(CleanPoE2Markup(obj.Description))
		} else {
			*m = ModText(CleanPoE2Markup(obj.Text))
		}
		return nil
	}
	*m = ModText(string(data))
	return nil
}

// League represents an entry from /api/trade2/data/leagues.
type League struct {
	ID    string `json:"id"`
	Realm string `json:"realm"`
	Text  string `json:"text"`
}

// StatGroup represents a category of stats (e.g. "Explicit", "Implicit", "Pseudo")
// from /api/trade2/data/stats.
type StatGroup struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Entries []StatEntry `json:"entries"`
}

// StatEntry represents a single searchable modifier in /api/trade2/data/stats.
type StatEntry struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Type   string `json:"type"`
	Option *struct {
		Options []struct {
			ID   any    `json:"id"`
			Text string `json:"text"`
		} `json:"options"`
	} `json:"option,omitempty"`
}

// ItemGroup represents a category of items from /api/trade2/data/items.
type ItemGroup struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Entries []ItemEntry `json:"entries"`
}

// ItemEntry represents a base type or unique item from /api/trade2/data/items.
type ItemEntry struct {
	Name  string `json:"name,omitempty"`
	Type  string `json:"type"`
	Text  string `json:"text"`
	Flags struct {
		Unique bool `json:"unique,omitempty"`
	} `json:"flags,omitempty"`
}

// StaticGroup represents a category from /api/trade2/data/static (currencies, icons, etc.).
type StaticGroup struct {
	ID      string        `json:"id"`
	Label   string        `json:"label"`
	Entries []StaticEntry `json:"entries"`
}

// StaticEntry represents an individual static entry (e.g. currency id -> text + image).
type StaticEntry struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Image string `json:"image,omitempty"`
}

// SearchRequest is the JSON payload for POST /api/trade2/search/poe2/{league}.
type SearchRequest struct {
	Query SearchQuery       `json:"query"`
	Sort  map[string]string `json:"sort"`
}

// SearchQuery defines the criteria inside SearchRequest.
type SearchQuery struct {
	Status  StatusOption   `json:"status"`
	Name    string         `json:"name,omitempty"`
	Type    string         `json:"type,omitempty"`
	Term    string         `json:"term,omitempty"`
	Stats   []StatFilterOp `json:"stats"`
	Filters *QueryFilters  `json:"filters,omitempty"`
}

// StatusOption selects online/offline/securable status ("online", "any", "securable", "available").
type StatusOption struct {
	Option string `json:"option"`
}

// StatFilterOp is a logical group ("and", "or", "count") of stat filters.
type StatFilterOp struct {
	Type     string       `json:"type"`
	Value    *MinMax      `json:"value,omitempty"`
	Filters  []StatFilter `json:"filters"`
	Disabled bool         `json:"disabled,omitempty"`
}

// StatFilter targets a specific stat ID with optional min/max roll bounds.
type StatFilter struct {
	ID       string  `json:"id"`
	Value    *MinMax `json:"value,omitempty"`
	Disabled bool    `json:"disabled,omitempty"`
}

// MinMax represents numeric bounds or an option ID in GGG trade filters.
type MinMax struct {
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
	Option any      `json:"option,omitempty"`
}

// OptionFilter is a string/boolean option wrapper used inside filter sections.
type OptionFilter struct {
	Option string `json:"option"`
}

// QueryFilters holds top-level trade2 filter sections.
type QueryFilters struct {
	TypeFilters      *TypeFiltersSection      `json:"type_filters,omitempty"`
	EquipmentFilters *EquipmentFiltersSection `json:"equipment_filters,omitempty"`
	MiscFilters      *MiscFiltersSection      `json:"misc_filters,omitempty"`
	MapFilters       *MapFiltersSection       `json:"map_filters,omitempty"`
	TradeFilters     *TradeFiltersSection     `json:"trade_filters,omitempty"`
}

type TypeFiltersSection struct {
	Disabled bool            `json:"disabled,omitempty"`
	Filters  TypeFilterItems `json:"filters"`
}

type TypeFilterItems struct {
	Category *OptionFilter `json:"category,omitempty"`
	Rarity   *OptionFilter `json:"rarity,omitempty"`
	ILvl     *MinMax       `json:"ilvl,omitempty"`
	Quality  *MinMax       `json:"quality,omitempty"`
}

type EquipmentFiltersSection struct {
	Disabled bool                 `json:"disabled,omitempty"`
	Filters  EquipmentFilterItems `json:"filters"`
}

type EquipmentFilterItems struct {
	DPS          *MinMax `json:"dps,omitempty"`
	PDPS         *MinMax `json:"pdps,omitempty"`
	EDPS         *MinMax `json:"edps,omitempty"`
	Armour       *MinMax `json:"ar,omitempty"`
	Evasion      *MinMax `json:"ev,omitempty"`
	EnergyShield *MinMax `json:"es,omitempty"`
	Spirit       *MinMax `json:"spirit,omitempty"`
	Block        *MinMax `json:"block,omitempty"`
	RuneSockets  *MinMax `json:"rune_sockets,omitempty"`
}

type MiscFiltersSection struct {
	Disabled bool            `json:"disabled,omitempty"`
	Filters  MiscFilterItems `json:"filters"`
}

type MiscFilterItems struct {
	Corrupted  *OptionFilter `json:"corrupted,omitempty"`
	Identified *OptionFilter `json:"identified,omitempty"`
	GemLevel   *MinMax       `json:"gem_level,omitempty"`
	GemSockets *MinMax       `json:"gem_sockets,omitempty"`
}

type MapFiltersSection struct {
	Disabled bool           `json:"disabled,omitempty"`
	Filters  MapFilterItems `json:"filters"`
}

type MapFilterItems struct {
	MapTier          *MinMax `json:"map_tier,omitempty"`
	MapIIR           *MinMax `json:"map_iir,omitempty"`
	MapBonus         *MinMax `json:"map_bonus,omitempty"`
	MapPackSize      *MinMax `json:"map_packsize,omitempty"`
	MapRevives       *MinMax `json:"map_revives,omitempty"`
	MapMagicMonsters *MinMax `json:"map_magic_monsters,omitempty"` // Monster Effectiveness
	MapRareMonsters  *MinMax `json:"map_rare_monsters,omitempty"`  // Monster Rarity
}

type TradeFiltersSection struct {
	Disabled bool             `json:"disabled,omitempty"`
	Filters  TradeFilterItems `json:"filters"`
}

type TradeFilterItems struct {
	Price *PriceFilter `json:"price,omitempty"`
}

type PriceFilter struct {
	Option string   `json:"option,omitempty"`
	Min    *float64 `json:"min,omitempty"`
	Max    *float64 `json:"max,omitempty"`
}

// SearchResponse is returned by POST /api/trade2/search/poe2/{league}.
type SearchResponse struct {
	ID      string   `json:"id"`
	Result  []string `json:"result"`
	Total   int      `json:"total"`
	Inexact bool     `json:"inexact,omitempty"`
}

// FetchResponse is returned by GET /api/trade2/fetch/{ids}?query={id}.
type FetchResponse struct {
	Result []ListingResult `json:"result"`
}

// ListingResult is a single listed item from the fetch endpoint.
type ListingResult struct {
	ID      string      `json:"id"`
	Listing ListingInfo `json:"listing"`
	Item    ListedItem  `json:"item"`
}

// OnlineStatus unmarshals GGG's listing.account.online field, which is either
// `false`/`null` (for offline / async Instant Buyout listings) or an object
// `{"league": "...", "status": "..."}` when the seller is online.
type OnlineStatus struct {
	Online bool   `json:"online"`
	League string `json:"league,omitempty"`
	Status string `json:"status,omitempty"`
}

func (o *OnlineStatus) UnmarshalJSON(data []byte) error {
	var b bool
	if err := json.Unmarshal(data, &b); err == nil {
		o.Online = b
		return nil
	}
	var obj struct {
		League string `json:"league"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &obj); err == nil {
		o.Online = true
		o.League = obj.League
		o.Status = obj.Status
		return nil
	}
	return nil
}

type ListingInfo struct {
	Method       string        `json:"method,omitempty"`
	Indexed      time.Time     `json:"indexed"`
	Price        *ListingPrice `json:"price,omitempty"`
	Fee          int           `json:"fee,omitempty"`
	Whisper      string        `json:"whisper,omitempty"`
	WhisperToken string        `json:"whisper_token,omitempty"`
	HideoutToken string        `json:"hideout_token,omitempty"`
	Account      struct {
		Name              string        `json:"name"`
		LastCharacterName string        `json:"lastCharacterName"`
		Online            *OnlineStatus `json:"online,omitempty"`
	} `json:"account"`
}

type ListingPrice struct {
	Type     string  `json:"type"`
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// ItemProperty represents a header property or requirement entry in trade2 fetch JSON.
type ItemProperty struct {
	Name        string  `json:"name"`
	Values      [][]any `json:"values,omitempty"`
	DisplayMode int     `json:"displayMode,omitempty"`
}

type ListedItem struct {
	Icon           string         `json:"icon,omitempty"`
	Name           string         `json:"name"`
	TypeLine       string         `json:"typeLine"`
	BaseType       string         `json:"baseType"`
	Rarity         string         `json:"rarity,omitempty"`
	FrameType      int            `json:"frameType,omitempty"`
	ILvl           int            `json:"ilvl"`
	Identified     *bool          `json:"identified,omitempty"`
	Corrupted      bool           `json:"corrupted,omitempty"`
	Properties     []ItemProperty `json:"properties,omitempty"`
	Requirements   []ItemProperty `json:"requirements,omitempty"`
	Sockets        []any          `json:"sockets,omitempty"`
	ImplicitMods   []ModText      `json:"implicitMods,omitempty"`
	ExplicitMods   []ModText      `json:"explicitMods,omitempty"`
	EnchantMods    []ModText      `json:"enchantMods,omitempty"`
	RuneMods       []ModText      `json:"runeMods,omitempty"`
	FracturedMods  []ModText      `json:"fracturedMods,omitempty"`
	DesecratedMods []ModText      `json:"desecratedMods,omitempty"`
	FlavourText    []string       `json:"flavourText,omitempty"`
}
