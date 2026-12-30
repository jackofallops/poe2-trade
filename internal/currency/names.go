package currency

import (
	"strings"

	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

// metadataToTradeID maps GGG Currency Exchange metadata short names to trade2 currency IDs.
var metadataToTradeID = map[string]string{
	"CurrencyModValues":           "divine",
	"CurrencyAddModToRare":        "exalted",
	"CurrencyAddModToRare2":       "greater-exalted-orb",
	"CurrencyAddModToRare3":       "perfect-exalted-orb",
	"CurrencyRerollRare":          "chaos",
	"CurrencyRerollRare2":         "greater-chaos-orb",
	"CurrencyRerollRare3":         "perfect-chaos-orb",
	"CurrencyUpgradeToRare":       "alch",
	"CurrencyUpgradeMagicToRare":  "regal",
	"CurrencyUpgradeMagicToRare2": "greater-regal-orb",
	"CurrencyUpgradeMagicToRare3": "perfect-regal-orb",
	"CurrencyRemoveMod":           "annul",
	"CurrencyCorrupt":             "vaal",
	"CurrencyUpgradeRandomly":     "chance",
	"CurrencyDuplicate":           "mirror",
	"CurrencyAddEquipmentSocket":  "artificers",
	"CurrencyUpgradeToMagic":      "transmute",
	"CurrencyUpgradeToMagic2":     "greater-orb-of-transmutation",
	"CurrencyUpgradeToMagic3":     "perfect-orb-of-transmutation",
	"CurrencyAddModToMagic":       "aug",
	"CurrencyAddModToMagic2":      "greater-orb-of-augmentation",
	"CurrencyAddModToMagic3":      "perfect-orb-of-augmentation",
	"CurrencyArmourQuality":       "scrap",
	"CurrencyWeaponQuality":       "whetstone",
	"CurrencyFlaskQuality":        "bauble",
	"CurrencyGemQuality":          "gcp",
	"CurrencyFracture":            "fracturing-orb",
	"CurrencyHinekoraLock":        "hinekoras-lock",
	"CurrencyIdentification":      "wisdom",
}

// fallbackDisplayNames provides friendly names when static.json hasn't been loaded.
var fallbackDisplayNames = map[string]string{
	"divine":                       "Divine Orb",
	"exalted":                      "Exalted Orb",
	"greater-exalted-orb":          "Greater Exalted Orb",
	"perfect-exalted-orb":          "Perfect Exalted Orb",
	"chaos":                        "Chaos Orb",
	"greater-chaos-orb":            "Greater Chaos Orb",
	"perfect-chaos-orb":            "Perfect Chaos Orb",
	"alch":                         "Orb of Alchemy",
	"regal":                        "Regal Orb",
	"greater-regal-orb":            "Greater Regal Orb",
	"perfect-regal-orb":            "Perfect Regal Orb",
	"annul":                        "Orb of Annulment",
	"vaal":                         "Vaal Orb",
	"chance":                       "Orb of Chance",
	"mirror":                       "Mirror of Kalandra",
	"artificers":                   "Artificer's Orb",
	"transmute":                    "Orb of Transmutation",
	"greater-orb-of-transmutation": "Greater Orb of Transmutation",
	"perfect-orb-of-transmutation": "Perfect Orb of Transmutation",
	"aug":                          "Orb of Augmentation",
	"greater-orb-of-augmentation":  "Greater Orb of Augmentation",
	"perfect-orb-of-augmentation":  "Perfect Orb of Augmentation",
	"scrap":                        "Armourer's Scrap",
	"whetstone":                    "Blacksmith's Whetstone",
	"bauble":                       "Glassblower's Bauble",
	"gcp":                          "Gemcutter's Prism",
	"fracturing-orb":               "Fracturing Orb",
	"hinekoras-lock":               "Hinekora's Lock",
	"wisdom":                       "Scroll of Wisdom",
}

// CanonicalID normalizes either a GGG metadata path ("Metadata/Items/Currency/CurrencyModValues")
// or a trade2 currency ID ("divine") into a single canonical ID.
func CanonicalID(raw string) string {
	short := ShortName(strings.TrimSpace(raw))
	if mapped, ok := metadataToTradeID[short]; ok {
		return mapped
	}
	return short
}

// NameResolver resolves currency/item IDs to human-readable display names using
// cached /api/trade2/data/static entries plus built-in fallbacks.
type NameResolver struct {
	names map[string]string
}

// NewNameResolver builds a NameResolver from cached static groups (may be nil).
func NewNameResolver(staticGroups []tradeapi.StaticGroup) *NameResolver {
	r := &NameResolver{
		names: make(map[string]string, len(fallbackDisplayNames)+64),
	}
	for k, v := range fallbackDisplayNames {
		r.names[k] = v
	}
	for _, g := range staticGroups {
		for _, e := range g.Entries {
			if e.ID != "" && e.Text != "" {
				r.names[e.ID] = e.Text
			}
		}
	}
	return r
}

// Display returns a human-readable name for a currency/metadata ID.
func (r *NameResolver) Display(rawID string) string {
	canon := CanonicalID(rawID)
	if r != nil {
		if name, ok := r.names[canon]; ok {
			return name
		}
	}
	if name, ok := fallbackDisplayNames[canon]; ok {
		return name
	}
	return ShortName(rawID)
}
