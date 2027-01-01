package matcher

import (
	"testing"

	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

func TestMatchItemAndBuildQuery(t *testing.T) {
	groups := []tradeapi.StatGroup{
		{
			ID:    "implicit",
			Label: "Implicit",
			Entries: []tradeapi.StatEntry{
				{ID: "implicit.stat_block", Text: "+#% to Block chance", Type: "implicit"},
			},
		},
		{
			ID:    "explicit",
			Label: "Explicit",
			Entries: []tradeapi.StatEntry{
				{ID: "explicit.stat_phys_pct", Text: "#% increased Physical Damage", Type: "explicit"},
				{ID: "explicit.stat_adds_phys", Text: "Adds # to # Physical Damage", Type: "explicit"},
				{ID: "explicit.stat_dex", Text: "+# to Dexterity", Type: "explicit"},
			},
		},
	}

	idx := NewIndex(groups)

	parsed := &item.Item{
		ItemClass: "Quarterstaves",
		Rarity:    item.RarityRare,
		Name:      "Gale Branch",
		BaseType:  "Barrier Quarterstaff",
		ItemLevel: 68,
		Mods: []item.Mod{
			{Kind: item.ModImplicit, Text: "+15% to Block chance", Values: []float64{15}},
			{Kind: item.ModExplicit, Text: "140% increased Physical Damage", Values: []float64{140}},
			{Kind: item.ModExplicit, Text: "Adds 14 to 28 Physical Damage", Values: []float64{14, 28}},
			{Kind: item.ModExplicit, Text: "+22 to Dexterity", Values: []float64{22}},
		},
	}

	matched := idx.MatchItem(parsed)
	if len(matched) != 4 {
		t.Fatalf("expected 4 matched mods, got %d", len(matched))
	}
	for i, m := range matched {
		if !m.Matched {
			t.Errorf("mod[%d] (%q) failed to match", i, m.Mod.Text)
		}
	}
	if matched[0].StatID != "implicit.stat_block" {
		t.Errorf("expected implicit.stat_block, got %q", matched[0].StatID)
	}
	if matched[2].StatID != "explicit.stat_adds_phys" {
		t.Errorf("expected explicit.stat_adds_phys, got %q", matched[2].StatID)
	}

	q := BuildQuery(parsed, matched, QueryOptions{
		Status:        "online",
		RollTolerance: 0.85,
	})

	if q.Query.Filters == nil || q.Query.Filters.TypeFilters == nil || q.Query.Filters.TypeFilters.Filters.Category.Option != "weapon.warstaff" {
		t.Fatalf("expected category weapon.warstaff, got %+v", q.Query.Filters)
	}
	if len(q.Query.Stats) != 1 || len(q.Query.Stats[0].Filters) != 4 {
		t.Fatalf("expected 4 stat filters, got %+v", q.Query.Stats)
	}
	// 140 * 0.85 = 119
	if got := *q.Query.Stats[0].Filters[1].Value.Min; got != 119 {
		t.Errorf("expected min=119 for 140%% phys with 0.85 tolerance, got %v", got)
	}
}

func TestPseudoStatSynthesisAndPreferPseudo(t *testing.T) {
	groups := []tradeapi.StatGroup{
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
				{ID: "explicit.stat_light", Text: "+#% to Lightning Resistance", Type: "explicit"},
			},
		},
	}

	idx := NewIndex(groups)
	ring := &item.Item{
		ItemClass: "Rings",
		Rarity:    item.RarityRare,
		Name:      "Viper Coil",
		BaseType:  "Sapphire Ring",
		Mods: []item.Mod{
			{Kind: item.ModImplicit, Text: "+28% to Cold Resistance", Values: []float64{28}},
			{Kind: item.ModExplicit, Text: "+92 to maximum Life", Values: []float64{92}},
			{Kind: item.ModExplicit, Text: "+35% to Fire Resistance", Values: []float64{35}},
			{Kind: item.ModExplicit, Text: "+30% to Lightning Resistance", Values: []float64{30}},
		},
	}

	pseudos := SynthesizePseudoStats(ring)
	if len(pseudos) != 1 || pseudos[0].StatID != PseudoTotalElementalRes || pseudos[0].Value != 93 {
		t.Fatalf("expected 93%% total elemental resistance pseudo stat, got %+v", pseudos)
	}

	matched := idx.MatchItem(ring)
	q := BuildQuery(ring, matched, QueryOptions{
		RollTolerance: 0.85,
		PreferPseudo:  true,
	})

	// Expect 2 filters: pseudo_total_elemental_resistance (floor(93*0.85)=79) + explicit.stat_life (floor(92*0.85)=78)
	got := q.Query.Stats[0].Filters
	if len(got) != 2 {
		t.Fatalf("expected 2 filters with PreferPseudo=true, got %+v", got)
	}
	if got[0].ID != PseudoTotalElementalRes || *got[0].Value.Min != 79 {
		t.Errorf("unexpected pseudo filter: %+v", got[0])
	}
	if got[1].ID != "explicit.stat_life" || *got[1].Value.Min != 78 {
		t.Errorf("unexpected life filter: %+v", got[1])
	}
}

func TestWaystoneQueryLocksExactTier(t *testing.T) {
	ws := &item.Item{
		ItemClass: "Waystones",
		Rarity:    item.RarityRare,
		Name:      "Gorgon's Tower",
		BaseType:  "Waystone (Tier 15)",
		Waystone:  &item.WaystoneStats{Tier: 15},
	}

	q := BuildQuery(ws, nil, QueryOptions{
		Status:             "available",
		MinWaystoneIIR:     80,
		MinWaystoneDrop:    150,
		MinWaystonePack:    20,
		MinWaystoneRevives: 1,
		MinMonsterEff:      30,
		MinMonsterRarity:   35,
	})
	if q.Query.Filters == nil || q.Query.Filters.MapFilters == nil || q.Query.Filters.MapFilters.Filters.MapTier == nil {
		t.Fatalf("expected map_tier filter, got %+v", q.Query.Filters)
	}
	mf := q.Query.Filters.MapFilters.Filters
	mt := mf.MapTier
	if mt.Min == nil || mt.Max == nil || *mt.Min != 15 || *mt.Max != 15 {
		t.Fatalf("expected exact tier min=15 max=15, got min=%v max=%v", mt.Min, mt.Max)
	}
	if mf.MapIIR == nil || *mf.MapIIR.Min != 80 || mf.MapBonus == nil || *mf.MapBonus.Min != 150 ||
		mf.MapPackSize == nil || *mf.MapPackSize.Min != 20 || mf.MapRevives == nil || *mf.MapRevives.Min != 1 ||
		mf.MapMagicMonsters == nil || *mf.MapMagicMonsters.Min != 30 || mf.MapRareMonsters == nil || *mf.MapRareMonsters.Min != 35 {
		t.Fatalf("unexpected map_filters: %+v", mf)
	}
}

func TestNormalCraftingBaseQuery(t *testing.T) {
	base := &item.Item{
		ItemClass: "Bows",
		Rarity:    item.RarityNormal,
		BaseType:  "Superior Gemini Bow",
		ItemLevel: 82,
		Quality:   20,
	}

	q := BuildQuery(base, nil, QueryOptions{
		Status:           "available",
		IncludeItemLevel: true,
		CorruptedMode:    "false",
	})
	if q.Query.Type != "Gemini Bow" {
		t.Fatalf("expected cleaned base type 'Gemini Bow', got %q", q.Query.Type)
	}
	if q.Query.Filters == nil || q.Query.Filters.TypeFilters == nil {
		t.Fatalf("expected type_filters")
	}
	tf := q.Query.Filters.TypeFilters.Filters
	if tf.Rarity == nil || tf.Rarity.Option != "normal" {
		t.Errorf("expected rarity=normal, got %+v", tf.Rarity)
	}
	if tf.ILvl == nil || *tf.ILvl.Min != 82 {
		t.Errorf("expected ilvl min=82, got %+v", tf.ILvl)
	}
}

func TestInvertedPolarityModMatching(t *testing.T) {
	groups := []tradeapi.StatGroup{
		{
			ID: "explicit",
			Entries: []tradeapi.StatEntry{
				{ID: "explicit.stat_stun_thresh", Text: "#% increased Stun Threshold", Type: "explicit"},
			},
		},
	}

	idx := NewIndex(groups)
	m := idx.MatchMod(item.Mod{
		Kind:   item.ModExplicit,
		Text:   "20% reduced Stun Threshold",
		Values: []float64{20},
	})
	if !m.Matched || !m.Inverted || m.StatID != "explicit.stat_stun_thresh" {
		t.Fatalf("expected inverted match to explicit.stat_stun_thresh, got %+v", m)
	}
	if len(m.Mod.Values) != 1 || m.Mod.Values[0] != -20 {
		t.Errorf("expected negated value -20, got %+v", m.Mod.Values)
	}
}

func TestMagicTwoHandSwordCategoryMapping(t *testing.T) {
	it := &item.Item{
		ItemClass: "Two Hand Swords",
		Rarity:    item.RarityMagic,
		BaseType:  "Mercenary's Ornate Longsword of Ferocity",
		Sockets:   1,
	}
	req := BuildQuery(it, nil, QueryOptions{Status: "available"})
	if req.Query.Type != "" {
		t.Errorf("expected empty Query.Type for Magic 2H sword, got %q", req.Query.Type)
	}
	if req.Query.Filters == nil || req.Query.Filters.TypeFilters == nil || req.Query.Filters.TypeFilters.Filters.Category == nil {
		t.Fatalf("expected type_filters.category")
	}
	if got := req.Query.Filters.TypeFilters.Filters.Category.Option; got != "weapon.twosword" {
		t.Errorf("expected weapon.twosword, got %q", got)
	}
}

func BenchmarkNormalizeTemplate(b *testing.B) {
	samples := []string{
		"+92 to maximum Life",
		"Adds 14 to 28 Physical Damage",
		"+(12–18)% to Block chance",
		"140% increased Physical Damage",
		"Allies in your Presence Gain 25% of Damage as Extra Chaos Damage",
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = normalizeTemplate(samples[i%len(samples)])
	}
}
