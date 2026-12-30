package matcher

import (
	"regexp"
	"strings"

	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

var (
	reNormNum   = regexp.MustCompile(`[+-]?\d+(?:\.\d+)?`)
	reNormHash  = regexp.MustCompile(`[+-]?#`)
	reMultiWS   = regexp.MustCompile(`\s+`)
	reRollRange = regexp.MustCompile(`\([+-]?\d+(?:\.\d+)?[–-][+-]?\d+(?:\.\d+)?\)`)
)

// MatchedMod pairs a parsed item.Mod with its matched GGG stat ID (if found).
type MatchedMod struct {
	Mod      item.Mod `json:"mod"`
	StatID   string   `json:"stat_id,omitempty"`
	StatText string   `json:"stat_text,omitempty"`
	StatType string   `json:"stat_type,omitempty"`
	Inverted bool     `json:"inverted,omitempty"` // true when matched via reduced<->increased / less<->more
	Matched  bool     `json:"matched"`
}

// Index maps normalized stat templates to GGG StatEntry records for O(1) lookup.
type Index struct {
	// byTypeAndKey[statType][normalizedTemplate] = entries
	byTypeAndKey map[string]map[string][]tradeapi.StatEntry
	// byKey[normalizedTemplate] = entries (fallback across types)
	byKey map[string][]tradeapi.StatEntry
}

// NewIndex builds a fast lookup index from /api/trade2/data/stats groups.
func NewIndex(groups []tradeapi.StatGroup) *Index {
	idx := &Index{
		byTypeAndKey: make(map[string]map[string][]tradeapi.StatEntry),
		byKey:        make(map[string][]tradeapi.StatEntry),
	}

	for _, g := range groups {
		for _, entry := range g.Entries {
			stType := strings.ToLower(strings.TrimSpace(entry.Type))
			if stType == "" {
				stType = strings.ToLower(strings.TrimSpace(g.ID))
			}

			key := normalizeTemplate(entry.Text)
			if key == "" {
				continue
			}

			if idx.byTypeAndKey[stType] == nil {
				idx.byTypeAndKey[stType] = make(map[string][]tradeapi.StatEntry)
			}
			idx.byTypeAndKey[stType][key] = append(idx.byTypeAndKey[stType][key], entry)
			idx.byKey[key] = append(idx.byKey[key], entry)
		}
	}

	return idx
}

// MatchItem matches every parsed mod on an item against the stat index.
func (idx *Index) MatchItem(it *item.Item) []MatchedMod {
	if it == nil {
		return nil
	}
	out := make([]MatchedMod, 0, len(it.Mods))
	for _, mod := range it.Mods {
		out = append(out, idx.MatchMod(mod))
	}
	return out
}

// MatchMod resolves a single item.Mod to a GGG StatEntry.
func (idx *Index) MatchMod(mod item.Mod) MatchedMod {
	res := MatchedMod{Mod: mod}
	if idx == nil {
		return res
	}

	key := normalizeTemplate(mod.Text)
	if key == "" {
		return res
	}

	if entry, ok := idx.lookup(string(mod.Kind), key); ok {
		res.StatID = entry.ID
		res.StatText = entry.Text
		res.StatType = entry.Type
		res.Matched = true
		return res
	}

	// Inverted polarity fallback (e.g. "20% reduced Stun Threshold" -> "#% increased Stun Threshold")
	if invKey, ok := invertTemplate(key); ok {
		if entry, found := idx.lookup(string(mod.Kind), invKey); found {
			res.StatID = entry.ID
			res.StatText = entry.Text
			res.StatType = entry.Type
			res.Inverted = true
			res.Matched = true
			if len(res.Mod.Values) > 0 {
				neg := make([]float64, len(res.Mod.Values))
				for i, v := range res.Mod.Values {
					neg[i] = -v
				}
				res.Mod.Values = neg
			}
			return res
		}
	}

	return res
}

func (idx *Index) lookup(preferredType, key string) (tradeapi.StatEntry, bool) {
	if entries := idx.byTypeAndKey[preferredType][key]; len(entries) > 0 {
		return pickBestEntry(entries), true
	}
	if preferredType != "explicit" {
		if entries := idx.byTypeAndKey["explicit"][key]; len(entries) > 0 {
			return pickBestEntry(entries), true
		}
	}
	if entries := idx.byKey[key]; len(entries) > 0 {
		return pickBestEntry(entries), true
	}
	return tradeapi.StatEntry{}, false
}

var polarityPairs = [][2]string{
	{" reduced ", " increased "},
	{" increased ", " reduced "},
	{" less ", " more "},
	{" more ", " less "},
	{" slower ", " faster "},
	{" faster ", " slower "},
}

func invertTemplate(key string) (string, bool) {
	padded := " " + key + " "
	for _, pair := range polarityPairs {
		if strings.Contains(padded, pair[0]) {
			replaced := strings.Replace(padded, pair[0], pair[1], 1)
			return strings.TrimSpace(replaced), true
		}
	}
	return "", false
}

func pickBestEntry(entries []tradeapi.StatEntry) tradeapi.StatEntry {
	// Prefer entries without "(local)" or with shortest canonical text when ambiguous.
	best := entries[0]
	for _, e := range entries[1:] {
		if !strings.Contains(strings.ToLower(e.Text), "(local)") && strings.Contains(strings.ToLower(best.Text), "(local)") {
			best = e
		}
	}
	return best
}

func normalizeTemplate(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	// Replace "(12–18)" style ranges with "#"
	s = reRollRange.ReplaceAllString(s, "#")
	// Replace concrete numbers (with optional +/-) with "#"
	s = reNormNum.ReplaceAllString(s, "#")
	// Normalize "+#" and "-#" to "#"
	s = reNormHash.ReplaceAllString(s, "#")
	// Collapse whitespace
	s = reMultiWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}
