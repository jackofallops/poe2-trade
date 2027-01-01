package item

// Rarity represents an item's PoE 2 rarity.
type Rarity string

const (
	RarityNormal   Rarity = "Normal"
	RarityMagic    Rarity = "Magic"
	RarityRare     Rarity = "Rare"
	RarityUnique   Rarity = "Unique"
	RarityCurrency Rarity = "Currency"
	RarityGem      Rarity = "Gem"
)

// ModKind classifies the origin of an item modifier.
type ModKind string

const (
	ModExplicit   ModKind = "explicit"
	ModImplicit   ModKind = "implicit"
	ModEnchant    ModKind = "enchant"
	ModRune       ModKind = "rune"
	ModFractured  ModKind = "fractured"
	ModDesecrated ModKind = "desecrated"
)

// DamageRange holds a min-max damage pair (e.g. 62-185).
type DamageRange struct {
	Min float64 `json:"min"`
	Max float64 `json:"max"`
}

func (d DamageRange) Average() float64 {
	return (d.Min + d.Max) / 2.0
}

// WeaponStats holds weapon combat properties parsed from the item header.
type WeaponStats struct {
	PhysicalDamage   *DamageRange  `json:"physical_damage,omitempty"`
	ElementalDamages []DamageRange `json:"elemental_damages,omitempty"`
	ChaosDamage      *DamageRange  `json:"chaos_damage,omitempty"`
	CritChance       float64       `json:"crit_chance,omitempty"`
	AttacksPerSecond float64       `json:"attacks_per_second,omitempty"`
}

func (w *WeaponStats) PDPS() float64 {
	if w == nil || w.PhysicalDamage == nil || w.AttacksPerSecond <= 0 {
		return 0
	}
	return w.PhysicalDamage.Average() * w.AttacksPerSecond
}

func (w *WeaponStats) EDPS() float64 {
	if w == nil || len(w.ElementalDamages) == 0 || w.AttacksPerSecond <= 0 {
		return 0
	}
	var avg float64
	for _, d := range w.ElementalDamages {
		avg += d.Average()
	}
	return avg * w.AttacksPerSecond
}

func (w *WeaponStats) TotalDPS() float64 {
	if w == nil || w.AttacksPerSecond <= 0 {
		return 0
	}
	dps := w.PDPS() + w.EDPS()
	if w.ChaosDamage != nil {
		dps += w.ChaosDamage.Average() * w.AttacksPerSecond
	}
	return dps
}

// DefenceStats holds armour/shield/spirit properties.
type DefenceStats struct {
	Armour       int `json:"armour,omitempty"`
	Evasion      int `json:"evasion,omitempty"`
	EnergyShield int `json:"energy_shield,omitempty"`
	BlockChance  int `json:"block_chance,omitempty"`
	Spirit       int `json:"spirit,omitempty"`
}

// WaystoneStats holds PoE 2 Waystone (map) properties.
type WaystoneStats struct {
	Tier                 int `json:"tier,omitempty"`
	ItemQuantity         int `json:"item_quantity,omitempty"`
	ItemRarity           int `json:"item_rarity,omitempty"`
	PackSize             int `json:"pack_size,omitempty"`
	DropChance           int `json:"drop_chance,omitempty"`
	Revives              int `json:"revives,omitempty"`
	MonsterEffectiveness int `json:"monster_effectiveness,omitempty"`
	MonsterRarity        int `json:"monster_rarity,omitempty"`
}

// Requirements holds equip requirements.
type Requirements struct {
	Level        int `json:"level,omitempty"`
	Strength     int `json:"strength,omitempty"`
	Dexterity    int `json:"dexterity,omitempty"`
	Intelligence int `json:"intelligence,omitempty"`
}

// Mod represents a parsed modifier line on an item.
type Mod struct {
	Kind    ModKind   `json:"kind"`
	Text    string    `json:"text"`     // cleaned mod text without trailing (implicit)/(rune) tags
	RawLine string    `json:"raw_line"` // original clipboard line
	Values  []float64 `json:"values,omitempty"`
	Tier    int       `json:"tier,omitempty"` // populated when copied with Ctrl+Alt+C
}

// Item is the structured representation of a PoE 2 clipboard item.
type Item struct {
	ItemClass    string         `json:"item_class"`
	Rarity       Rarity         `json:"rarity"`
	Name         string         `json:"name,omitempty"`
	BaseType     string         `json:"base_type"`
	Quality      int            `json:"quality,omitempty"`
	ItemLevel    int            `json:"item_level,omitempty"`
	GemLevel     int            `json:"gem_level,omitempty"`
	StackSize    int            `json:"stack_size,omitempty"`
	MaxStackSize int            `json:"max_stack_size,omitempty"`
	Sockets      int            `json:"sockets,omitempty"`
	Weapon       *WeaponStats   `json:"weapon,omitempty"`
	Defence      *DefenceStats  `json:"defence,omitempty"`
	Waystone     *WaystoneStats `json:"waystone,omitempty"`
	Requirements Requirements   `json:"requirements,omitempty"`
	Corrupted     bool           `json:"corrupted,omitempty"`
	Unidentified  bool           `json:"unidentified,omitempty"`
	Mirrored      bool           `json:"mirrored,omitempty"`
	Split         bool           `json:"split,omitempty"`
	GrantedSkills []string       `json:"granted_skills,omitempty"`
	FlavourText   []string       `json:"flavour_text,omitempty"`
	Mods          []Mod          `json:"mods,omitempty"`
}
