package matcher

import (
	"math"
	"strings"

	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

// QueryOptions controls how BuildQuery constructs a PoE 2 trade search request.
type QueryOptions struct {
	// Status is "online", "securable", "available", or "any" (default "online").
	Status string
	// RollTolerance scales rolled mod values down for the min bound (e.g. 0.85 = 85% of rolled value).
	// Set to 0 to omit numeric min bounds on mods.
	RollTolerance float64
	// IncludeItemLevel adds an ilvl min filter for non-unique gear.
	IncludeItemLevel bool
	// IncludeQuality adds a min quality filter when item.Quality > 0.
	IncludeQuality bool
	// MinSockets adds an equipment rune_sockets min filter when > 0.
	MinSockets int
	// MinDPS / MaxDPS add equipment dps bounds when > 0.
	MinDPS float64
	MaxDPS float64
	// Waystone map_filters overrides (0 = omit)
	MinWaystoneIIR     int
	MaxWaystoneIIR     int
	MinWaystoneDrop    int
	MaxWaystoneDrop    int
	MinWaystonePack    int
	MaxWaystonePack    int
	MinWaystoneRevives int
	MaxWaystoneRevives int
	MinMonsterEff      int
	MaxMonsterEff      int
	MinMonsterRarity   int
	MaxMonsterRarity   int
	// CorruptedMode is "", "any", "true", or "false". If empty, falls back to IncludeCorrupted / it.Corrupted.
	CorruptedMode string
	// IncludeCorrupted explicitly filters corrupted status when false; always filters if item is corrupted.
	IncludeCorrupted bool
	// PreferPseudo replaces individual multi-resistance / multi-attribute / multi-life mods
	// with aggregate PoE 2 pseudo-stat filters for broader, more accurate rare item comps.
	PreferPseudo bool
	// SelectedStatIDs restricts which matched mods are included; if empty, all matched mods are included.
	SelectedStatIDs map[string]bool
}

// BuildQuery converts a parsed item and its matched mods into a GGG trade2 SearchRequest.
func BuildQuery(it *item.Item, matched []MatchedMod, opts QueryOptions) *tradeapi.SearchRequest {
	status := opts.Status
	if status == "" {
		status = "online"
	}

	req := &tradeapi.SearchRequest{
		Query: tradeapi.SearchQuery{
			Status: tradeapi.StatusOption{Option: status},
			Stats:  []tradeapi.StatFilterOp{{Type: "and", Filters: []tradeapi.StatFilter{}}},
		},
		Sort: map[string]string{"price": "asc"},
	}

	if it == nil {
		return req
	}

	filters := &tradeapi.QueryFilters{}
	hasFilters := false

	// Uniques, Currency, and Gems can be searched directly by Name/Type.
	switch it.Rarity {
	case item.RarityUnique:
		if it.Name != "" {
			req.Query.Name = it.Name
		}
		req.Query.Type = it.BaseType
	case item.RarityCurrency:
		req.Query.Type = it.BaseType
	case item.RarityGem:
		req.Query.Type = it.BaseType
		if it.GemLevel > 0 {
			lvl := float64(it.GemLevel)
			filters.MiscFilters = &tradeapi.MiscFiltersSection{
				Filters: tradeapi.MiscFilterItems{
					GemLevel: &tradeapi.MinMax{Min: &lvl},
				},
			}
			hasFilters = true
		}
	case item.RarityNormal:
		// Crafting base: search exact base type + normal rarity.
		if base := cleanBaseType(it.BaseType); base != "" {
			req.Query.Type = base
		}
		filters.TypeFilters = &tradeapi.TypeFiltersSection{
			Filters: tradeapi.TypeFilterItems{
				Rarity: &tradeapi.OptionFilter{Option: "normal"},
			},
		}
		hasFilters = true
	default:
		// Magic / Rare: match by category (or BaseType fallback for non-Magic items,
		// since Magic BaseTypes contain prefix/suffix names that GGG rejects in `type`).
		if cat := mapItemClassToCategory(it.ItemClass); cat != "" {
			filters.TypeFilters = &tradeapi.TypeFiltersSection{
				Filters: tradeapi.TypeFilterItems{
					Category: &tradeapi.OptionFilter{Option: cat},
				},
			}
			hasFilters = true
		} else if it.BaseType != "" && it.Rarity != item.RarityMagic {
			req.Query.Type = cleanBaseType(it.BaseType)
		}
	}

	// Waystone filters (exact tier match: min == max, plus optional IIR/Drop/Pack/Revives/Effectiveness/MonsterRarity)
	ensureMapFilters := func() *tradeapi.MapFilterItems {
		if filters.MapFilters == nil {
			filters.MapFilters = &tradeapi.MapFiltersSection{}
		}
		hasFilters = true
		return &filters.MapFilters.Filters
	}
	if it.Waystone != nil && it.Waystone.Tier > 0 {
		tier := float64(it.Waystone.Tier)
		ensureMapFilters().MapTier = &tradeapi.MinMax{Min: &tier, Max: &tier}
	}
	intRange := func(minV, maxV int) *tradeapi.MinMax {
		mm := &tradeapi.MinMax{}
		if minV > 0 {
			v := float64(minV)
			mm.Min = &v
		}
		if maxV > 0 && maxV >= minV {
			v := float64(maxV)
			mm.Max = &v
		}
		return mm
	}
	if opts.MinWaystoneIIR > 0 || opts.MaxWaystoneIIR > 0 {
		ensureMapFilters().MapIIR = intRange(opts.MinWaystoneIIR, opts.MaxWaystoneIIR)
	}
	if opts.MinWaystoneDrop > 0 || opts.MaxWaystoneDrop > 0 {
		ensureMapFilters().MapBonus = intRange(opts.MinWaystoneDrop, opts.MaxWaystoneDrop)
	}
	if opts.MinWaystonePack > 0 || opts.MaxWaystonePack > 0 {
		ensureMapFilters().MapPackSize = intRange(opts.MinWaystonePack, opts.MaxWaystonePack)
	}
	if opts.MinWaystoneRevives > 0 || opts.MaxWaystoneRevives > 0 {
		ensureMapFilters().MapRevives = intRange(opts.MinWaystoneRevives, opts.MaxWaystoneRevives)
	}
	if opts.MinMonsterEff > 0 || opts.MaxMonsterEff > 0 {
		ensureMapFilters().MapMagicMonsters = intRange(opts.MinMonsterEff, opts.MaxMonsterEff)
	}
	if opts.MinMonsterRarity > 0 || opts.MaxMonsterRarity > 0 {
		ensureMapFilters().MapRareMonsters = intRange(opts.MinMonsterRarity, opts.MaxMonsterRarity)
	}

	// Item level & Quality filters
	if opts.IncludeItemLevel && it.ItemLevel > 0 && it.Rarity != item.RarityUnique && it.Rarity != item.RarityCurrency {
		ilvl := float64(it.ItemLevel)
		if filters.TypeFilters == nil {
			filters.TypeFilters = &tradeapi.TypeFiltersSection{}
		}
		filters.TypeFilters.Filters.ILvl = &tradeapi.MinMax{Min: &ilvl}
		hasFilters = true
	}
	if opts.IncludeQuality && it.Quality > 0 {
		q := float64(it.Quality)
		if filters.TypeFilters == nil {
			filters.TypeFilters = &tradeapi.TypeFiltersSection{}
		}
		filters.TypeFilters.Filters.Quality = &tradeapi.MinMax{Min: &q}
		hasFilters = true
	}

	// Rune Sockets & Weapon DPS filters
	if opts.MinSockets > 0 {
		s := float64(opts.MinSockets)
		if filters.EquipmentFilters == nil {
			filters.EquipmentFilters = &tradeapi.EquipmentFiltersSection{}
		}
		filters.EquipmentFilters.Filters.RuneSockets = &tradeapi.MinMax{Min: &s}
		hasFilters = true
	}
	if opts.MinDPS > 0 || opts.MaxDPS > 0 {
		if filters.EquipmentFilters == nil {
			filters.EquipmentFilters = &tradeapi.EquipmentFiltersSection{}
		}
		mm := &tradeapi.MinMax{}
		if opts.MinDPS > 0 {
			d := opts.MinDPS
			mm.Min = &d
		}
		if opts.MaxDPS > 0 && opts.MaxDPS >= opts.MinDPS {
			d := opts.MaxDPS
			mm.Max = &d
		}
		filters.EquipmentFilters.Filters.DPS = mm
		hasFilters = true
	}

	// Corrupted filter
	corruptedOpt := ""
	switch opts.CorruptedMode {
	case "true", "false":
		corruptedOpt = opts.CorruptedMode
	case "any":
		corruptedOpt = ""
	default:
		if it.Corrupted {
			corruptedOpt = "true"
		} else if opts.IncludeCorrupted {
			corruptedOpt = "false"
		}
	}
	if corruptedOpt != "" {
		if filters.MiscFilters == nil {
			filters.MiscFilters = &tradeapi.MiscFiltersSection{}
		}
		filters.MiscFilters.Filters.Corrupted = &tradeapi.OptionFilter{Option: corruptedOpt}
		hasFilters = true
	}

	if hasFilters {
		req.Query.Filters = filters
	}

	// Attach matched stat filters for Rare/Magic items (and optionally Uniques when explicitly selected).
	if it.Rarity == item.RarityRare || it.Rarity == item.RarityMagic || len(opts.SelectedStatIDs) > 0 {
		statFilters := make([]tradeapi.StatFilter, 0, len(matched))
		replacedIdx := map[int]bool{}

		if opts.PreferPseudo && len(opts.SelectedStatIDs) == 0 {
			pseudos := SynthesizePseudoStats(it)
			// Prefer total elemental resistance (and keep chaos separate) rather than double-counting both total_ele and total_res.
			for _, ps := range pseudos {
				if ps.StatID == PseudoTotalRes {
					continue
				}
				sf := tradeapi.StatFilter{ID: ps.StatID}
				if opts.RollTolerance > 0 && ps.Value > 0 {
					minVal := math.Floor(ps.Value * opts.RollTolerance)
					if minVal > 0 {
						sf.Value = &tradeapi.MinMax{Min: &minVal}
					}
				}
				statFilters = append(statFilters, sf)
				for _, idx := range ps.SourceIndices {
					replacedIdx[idx] = true
				}
			}
		}

		for i, m := range matched {
			if replacedIdx[i] {
				continue
			}
			if !m.Matched || m.StatID == "" {
				continue
			}
			if len(opts.SelectedStatIDs) > 0 && !opts.SelectedStatIDs[m.StatID] {
				continue
			}

			sf := tradeapi.StatFilter{ID: m.StatID}
			if opts.RollTolerance > 0 && len(m.Mod.Values) > 0 {
				avg := averageValues(m.Mod.Values)
				if avg > 0 {
					minVal := math.Floor(avg * opts.RollTolerance)
					if minVal > 0 {
						sf.Value = &tradeapi.MinMax{Min: &minVal}
					}
				}
			}
			statFilters = append(statFilters, sf)
		}
		req.Query.Stats[0].Filters = statFilters
	}

	return req
}

func cleanBaseType(base string) string {
	base = strings.TrimSpace(base)
	for _, prefix := range []string{"Superior ", "Exceptional "} {
		base = strings.TrimPrefix(base, prefix)
	}
	return strings.TrimSpace(base)
}

func averageValues(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

// mapItemClassToCategory maps PoE 2 clipboard "Item Class:" values to GGG trade2 category options.
func mapItemClassToCategory(itemClass string) string {
	switch strings.ToLower(strings.TrimSpace(itemClass)) {
	case "body armours":
		return "armour.chest"
	case "helmets":
		return "armour.helmet"
	case "gloves":
		return "armour.gloves"
	case "boots":
		return "armour.boots"
	case "shields":
		return "armour.shield"
	case "foci":
		return "armour.focus"
	case "bucklers":
		return "armour.buckler"
	case "quivers":
		return "armour.quiver"
	case "amulets":
		return "accessory.amulet"
	case "rings":
		return "accessory.ring"
	case "belts":
		return "accessory.belt"
	case "bows":
		return "weapon.bow"
	case "crossbows":
		return "weapon.crossbow"
	case "quarterstaves":
		return "weapon.warstaff"
	case "staves":
		return "weapon.staff"
	case "wands":
		return "weapon.wand"
	case "sceptres":
		return "weapon.sceptre"
	case "one hand swords", "one-handed swords":
		return "weapon.onesword"
	case "two hand swords", "two-handed swords":
		return "weapon.twosword"
	case "one hand axes", "one-handed axes":
		return "weapon.oneaxe"
	case "two hand axes", "two-handed axes":
		return "weapon.twoaxe"
	case "one hand maces", "one-handed maces":
		return "weapon.onemace"
	case "two hand maces", "two-handed maces":
		return "weapon.twomace"
	case "claws":
		return "weapon.claw"
	case "daggers":
		return "weapon.dagger"
	case "flails":
		return "weapon.flail"
	case "spears":
		return "weapon.spear"
	case "talismans":
		return "weapon.talisman"
	case "traps":
		return "weapon.trap"
	case "fishing rods":
		return "weapon.rod"
	case "life flasks":
		return "flask.life"
	case "mana flasks":
		return "flask.mana"
	case "charms":
		return "flask.charm"
	case "waystones":
		return "map.waystone"
	case "tablets", "precursor tablets":
		return "map.tablet"
	case "expedition logbooks", "logbooks":
		return "map.logbook"
	case "trial coins", "djinn baryas":
		return "map.barya"
	case "inscribed ultimatums":
		return "map.ultimatum"
	case "relics":
		return "sanctum.relic"
	case "jewels":
		return "jewel"
	default:
		return ""
	}
}
