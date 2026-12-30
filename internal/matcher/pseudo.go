package matcher

import (
	"fmt"
	"strings"

	"github.com/jackofallops/poe2-trade/internal/item"
)

const (
	PseudoTotalElementalRes = "pseudo.pseudo_total_elemental_resistance"
	PseudoTotalRes          = "pseudo.pseudo_total_resistance"
	PseudoTotalChaosRes     = "pseudo.pseudo_total_chaos_resistance"
	PseudoTotalLife         = "pseudo.pseudo_total_life"
	PseudoTotalMana         = "pseudo.pseudo_total_mana"
	PseudoTotalAttributes   = "pseudo.pseudo_total_attributes"
)

// PseudoStat represents a synthesized aggregate modifier derived from an item's mods.
type PseudoStat struct {
	StatID       string  `json:"stat_id"`
	Text         string  `json:"text"`
	Value        float64 `json:"value"`
	SourceCount  int     `json:"source_count"`
	SourceIndices []int  `json:"source_indices"` // indices into item.Mods / matched slice
}

// SynthesizePseudoStats computes aggregate PoE 2 pseudo-stats (total elemental resistance,
// total resistance, total life, total attributes, etc.) from an item's parsed mods.
func SynthesizePseudoStats(it *item.Item) []PseudoStat {
	if it == nil || len(it.Mods) == 0 {
		return nil
	}

	var (
		eleResVal    float64
		eleResIdx    []int
		chaosResVal  float64
		chaosResIdx  []int
		lifeVal      float64
		lifeIdx      []int
		manaVal      float64
		manaIdx      []int
		attrVal      float64
		attrIdx      []int
	)

	for i, m := range it.Mods {
		if len(m.Values) == 0 {
			continue
		}
		v := m.Values[0]
		norm := normalizeTemplate(m.Text)

		switch norm {
		case "#% to fire resistance", "#% to cold resistance", "#% to lightning resistance":
			eleResVal += v
			eleResIdx = append(eleResIdx, i)
		case "#% to all elemental resistances":
			eleResVal += v * 3
			eleResIdx = append(eleResIdx, i)
		case "#% to fire and cold resistances", "#% to fire and lightning resistances", "#% to cold and lightning resistances":
			eleResVal += v * 2
			eleResIdx = append(eleResIdx, i)
		case "#% to chaos resistance":
			chaosResVal += v
			chaosResIdx = append(chaosResIdx, i)
		case "# to maximum life":
			lifeVal += v
			lifeIdx = append(lifeIdx, i)
		case "# to maximum mana":
			manaVal += v
			manaIdx = append(manaIdx, i)
		case "# to strength", "# to dexterity", "# to intelligence":
			attrVal += v
			attrIdx = append(attrIdx, i)
		case "# to all attributes":
			attrVal += v * 3
			attrIdx = append(attrIdx, i)
		default:
			// Dual-attribute mods like "+# to Strength and Dexterity"
			if strings.HasPrefix(norm, "# to ") && strings.Contains(norm, " and ") &&
				(strings.Contains(norm, "strength") || strings.Contains(norm, "dexterity") || strings.Contains(norm, "intelligence")) {
				attrVal += v * 2
				attrIdx = append(attrIdx, i)
			}
		}
	}

	var out []PseudoStat
	if eleResVal > 0 && len(eleResIdx) >= 2 {
		out = append(out, PseudoStat{
			StatID:        PseudoTotalElementalRes,
			Text:          fmt.Sprintf("+%.0f%% total Elemental Resistance", eleResVal),
			Value:         eleResVal,
			SourceCount:   len(eleResIdx),
			SourceIndices: eleResIdx,
		})
	}
	if eleResVal > 0 && chaosResVal > 0 {
		combined := append(append([]int(nil), eleResIdx...), chaosResIdx...)
		out = append(out, PseudoStat{
			StatID:        PseudoTotalRes,
			Text:          fmt.Sprintf("+%.0f%% total Resistance", eleResVal+chaosResVal),
			Value:         eleResVal + chaosResVal,
			SourceCount:   len(combined),
			SourceIndices: combined,
		})
	}
	if lifeVal > 0 && len(lifeIdx) >= 2 {
		out = append(out, PseudoStat{
			StatID:        PseudoTotalLife,
			Text:          fmt.Sprintf("+%.0f total maximum Life", lifeVal),
			Value:         lifeVal,
			SourceCount:   len(lifeIdx),
			SourceIndices: lifeIdx,
		})
	}
	if manaVal > 0 && len(manaIdx) >= 2 {
		out = append(out, PseudoStat{
			StatID:        PseudoTotalMana,
			Text:          fmt.Sprintf("+%.0f total maximum Mana", manaVal),
			Value:         manaVal,
			SourceCount:   len(manaIdx),
			SourceIndices: manaIdx,
		})
	}
	if attrVal > 0 && len(attrIdx) >= 2 {
		out = append(out, PseudoStat{
			StatID:        PseudoTotalAttributes,
			Text:          fmt.Sprintf("+%.0f total to Attributes", attrVal),
			Value:         attrVal,
			SourceCount:   len(attrIdx),
			SourceIndices: attrIdx,
		})
	}

	return out
}
