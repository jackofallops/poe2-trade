package matcher

import (
	"strings"

	"github.com/jackofallops/poe2-trade/internal/item"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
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

// normalizeTemplate is a single-pass, zero-regex normalizer that lowercases,
// collapses whitespace, and converts numbers, +/-# placeholders, and "(lo-hi)" roll ranges to "#".
func normalizeTemplate(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}

	var b strings.Builder
	b.Grow(len(s))

	n := len(s)
	prevSpace := true // trims leading whitespace

	for i := 0; i < n; {
		c := s[i]

		// Collapse ASCII whitespace
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			i++
			continue
		}

		// Handle "(lo-hi)" or "(lo–hi)" range notation -> "#"
		if c == '(' {
			if end := matchRollRange(s, i); end > i {
				b.WriteByte('#')
				prevSpace = false
				i = end
				continue
			}
		}

		// Handle optional leading +/- followed by a digit or '#'
		if (c == '+' || c == '-') && i+1 < n {
			next := s[i+1]
			if next == '#' {
				b.WriteByte('#')
				prevSpace = false
				i += 2
				continue
			}
			if next >= '0' && next <= '9' {
				i = skipNumber(s, i+1)
				b.WriteByte('#')
				prevSpace = false
				continue
			}
		}

		// Bare number -> "#"
		if c >= '0' && c <= '9' {
			i = skipNumber(s, i)
			b.WriteByte('#')
			prevSpace = false
			continue
		}

		// ASCII lowercase fast path
		if c >= 'A' && c <= 'Z' {
			b.WriteByte(c + ('a' - 'A'))
		} else {
			b.WriteByte(c)
		}
		prevSpace = false
		i++
	}

	out := b.String()
	if len(out) > 0 && out[len(out)-1] == ' ' {
		out = out[:len(out)-1]
	}
	return out
}

func skipNumber(s string, i int) int {
	n := len(s)
	for i < n && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i+1 < n && s[i] == '.' && s[i+1] >= '0' && s[i+1] <= '9' {
		i++
		for i < n && s[i] >= '0' && s[i] <= '9' {
			i++
		}
	}
	return i
}

// matchRollRange matches "([+-]?num[-–][+-]?num)" starting at s[i]=='(' and returns the index after ')'.
func matchRollRange(s string, i int) int {
	n := len(s)
	j := i + 1
	if j < n && (s[j] == '+' || s[j] == '-') {
		j++
	}
	if j >= n || s[j] < '0' || s[j] > '9' {
		return i
	}
	j = skipNumber(s, j)
	if j >= n {
		return i
	}
	// Match ASCII '-' or UTF-8 en-dash '–' (0xE2 0x80 0x93)
	if s[j] == '-' {
		j++
	} else if j+2 < n && s[j] == 0xE2 && s[j+1] == 0x80 && s[j+2] == 0x93 {
		j += 3
	} else {
		return i
	}
	if j < n && (s[j] == '+' || s[j] == '-') {
		j++
	}
	if j >= n || s[j] < '0' || s[j] > '9' {
		return i
	}
	j = skipNumber(s, j)
	if j < n && s[j] == ')' {
		return j + 1
	}
	return i
}
