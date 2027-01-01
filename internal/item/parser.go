package item

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	reSeparator      = regexp.MustCompile(`^[-=]{4,}$`)
	reNumber         = regexp.MustCompile(`[+-]?\d+(?:\.\d+)?`)
	reDamageRange    = regexp.MustCompile(`(\d+(?:\.\d+)?)\s*-\s*(\d+(?:\.\d+)?)`)
	reAdvModHeader   = regexp.MustCompile(`^\{.*?\(Tier:\s*(\d+)\).*\}$`)
	reInlineRoll     = regexp.MustCompile(`([+-]?\d+(?:\.\d+)?)\([+-]?\d+(?:\.\d+)?[–-][+-]?\d+(?:\.\d+)?\)`)
	reRollRange      = regexp.MustCompile(`\(([+-]?\d+(?:\.\d+)?)[–-]([+-]?\d+(?:\.\d+)?)\)`)
	reUnscalableSuf  = regexp.MustCompile(`\s*[—–-]\s*Unscalable Value$`)
	reBaseTier       = regexp.MustCompile(`\(Tier\s+(\d+)\)`)
)

// Parse parses raw PoE 2 clipboard text (from Ctrl+C or Ctrl+Alt+C) into a structured Item.
func Parse(raw string) (*Item, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.TrimSpace(normalized)
	if normalized == "" {
		return nil, fmt.Errorf("empty clipboard text")
	}

	sections := splitSections(normalized)
	if len(sections) == 0 {
		return nil, fmt.Errorf("no sections found in clipboard text")
	}

	it := &Item{}
	if err := parseHeader(it, sections[0]); err != nil {
		return nil, err
	}

	// Track whether we've passed the Item Level / Requirements / Properties block so we know
	// subsequent unlabeled sections are modifiers.
	seenItemLevel := false
	seenMetaBoundary := false
	seenExplicitMods := false

	for idx := 1; idx < len(sections); idx++ {
		sec := sections[idx]
		if len(sec) == 0 {
			continue
		}

		// Single-line flags
		if len(sec) == 1 {
			switch sec[0] {
			case "Corrupted":
				it.Corrupted = true
				continue
			case "Unidentified":
				it.Unidentified = true
				continue
			case "Mirrored":
				it.Mirrored = true
				continue
			case "Split":
				it.Split = true
				continue
			}
		}

		if sec[0] == "Requirements:" {
			parseRequirements(it, sec[1:])
			seenMetaBoundary = true
			continue
		}

		if strings.HasPrefix(sec[0], "Requires:") {
			parseSingleLineRequires(it, sec[0])
			seenMetaBoundary = true
			continue
		}

		if strings.HasPrefix(sec[0], "Sockets:") {
			parseSockets(it, sec[0])
			seenMetaBoundary = true
			continue
		}

		if strings.HasPrefix(sec[0], "Item Level:") {
			it.ItemLevel = parseFirstInt(sec[0])
			seenItemLevel = true
			seenMetaBoundary = true
			continue
		}

		// Granted skills section (e.g. "Grants Skill: Raise Shield")
		if isGrantedSkillSection(sec) {
			for _, l := range sec {
				it.GrantedSkills = append(it.GrantedSkills, strings.TrimSpace(strings.TrimPrefix(l, "Grants Skill:")))
			}
			continue
		}

		// Property sections (weapon/defence/waystone/gem/stack) usually appear before Item Level,
		// though Waystone quant/rarity/drop-chance can appear later as key: value lines.
		if isPropertySection(sec) {
			parseProperties(it, sec)
			continue
		}

		// Skip obvious flavour / help / note sections.
		if isHelpOrFlavourSection(sec) {
			continue
		}

		// On Unique items, once explicit mods have been parsed, a subsequent unlabeled prose
		// section (with no mod tags and no Ctrl+Alt+C "{ ... Modifier ... }" headers) is flavour text.
		if it.Rarity == RarityUnique && seenExplicitMods && !sectionHasModTags(sec) {
			it.FlavourText = append(it.FlavourText, sec...)
			continue
		}

		// If we've seen Item Level or metadata, or if any line carries an explicit mod tag, parse as mods.
		if seenItemLevel || seenMetaBoundary || sectionHasModTags(sec) || it.Rarity == RarityRare || it.Rarity == RarityMagic || it.Rarity == RarityUnique {
			hasExplicit := parseModSection(it, sec)
			if hasExplicit {
				seenExplicitMods = true
			}
		}
	}

	// Fallback: if this is a Waystone and Tier wasn't parsed from a property line,
	// extract it from BaseType like "Waystone (Tier 15)".
	if strings.EqualFold(it.ItemClass, "Waystones") && (it.Waystone == nil || it.Waystone.Tier == 0) {
		if m := reBaseTier.FindStringSubmatch(it.BaseType); len(m) == 2 {
			if t, err := strconv.Atoi(m[1]); err == nil && t > 0 {
				if it.Waystone == nil {
					it.Waystone = &WaystoneStats{}
				}
				it.Waystone.Tier = t
			}
		}
	}

	return it, nil
}

func splitSections(text string) [][]string {
	lines := strings.Split(text, "\n")
	var sections [][]string
	var cur []string
	for _, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if reSeparator.MatchString(line) {
			if len(cur) > 0 {
				sections = append(sections, cur)
				cur = nil
			}
			continue
		}
		if line != "" {
			cur = append(cur, line)
		}
	}
	if len(cur) > 0 {
		sections = append(sections, cur)
	}
	return sections
}

func parseHeader(it *Item, lines []string) error {
	var nameLines []string
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "Item Class:"):
			it.ItemClass = strings.TrimSpace(strings.TrimPrefix(line, "Item Class:"))
		case strings.HasPrefix(line, "Rarity:"):
			it.Rarity = Rarity(strings.TrimSpace(strings.TrimPrefix(line, "Rarity:")))
		default:
			nameLines = append(nameLines, line)
		}
	}

	if it.Rarity == "" {
		return fmt.Errorf("missing Rarity line; not a valid PoE 2 item")
	}

	if len(nameLines) >= 2 {
		it.Name = nameLines[0]
		it.BaseType = nameLines[1]
	} else if len(nameLines) == 1 {
		it.BaseType = nameLines[0]
	} else {
		return fmt.Errorf("missing item name/base type")
	}

	return nil
}

func parseRequirements(it *Item, lines []string) {
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "Level:"):
			it.Requirements.Level = parseFirstInt(line)
		case strings.HasPrefix(line, "Str:"), strings.HasPrefix(line, "Strength:"):
			it.Requirements.Strength = parseFirstInt(line)
		case strings.HasPrefix(line, "Dex:"), strings.HasPrefix(line, "Dexterity:"):
			it.Requirements.Dexterity = parseFirstInt(line)
		case strings.HasPrefix(line, "Int:"), strings.HasPrefix(line, "Intelligence:"):
			it.Requirements.Intelligence = parseFirstInt(line)
		}
	}
}

// parseSingleLineRequires handles PoE 2 single-line requirements like "Requires: Level 32, 45 Str".
func parseSingleLineRequires(it *Item, line string) {
	rest := strings.TrimSpace(strings.TrimPrefix(line, "Requires:"))
	for _, part := range strings.Split(rest, ",") {
		p := strings.TrimSpace(part)
		lower := strings.ToLower(p)
		switch {
		case strings.HasPrefix(lower, "level"):
			it.Requirements.Level = parseFirstInt(p)
		case strings.Contains(lower, "str"):
			it.Requirements.Strength = parseFirstInt(p)
		case strings.Contains(lower, "dex"):
			it.Requirements.Dexterity = parseFirstInt(p)
		case strings.Contains(lower, "int"):
			it.Requirements.Intelligence = parseFirstInt(p)
		}
	}
}

func parseSockets(it *Item, line string) {
	val := strings.TrimSpace(strings.TrimPrefix(line, "Sockets:"))
	count := 0
	for _, r := range val {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			count++
		}
	}
	it.Sockets = count
}

func isQualityLine(line string) bool {
	return strings.HasPrefix(line, "Quality:") || strings.HasPrefix(line, "Quality (")
}

func isPropertySection(lines []string) bool {
	if len(lines) > 0 && (strings.HasPrefix(lines[0], "Waystone Tier:") || strings.HasPrefix(lines[0], "Map Tier:") || isQualityLine(lines[0])) {
		return true
	}
	propPrefixes := []string{
		"Quality:", "Quality (", "Physical Damage:", "Elemental Damage:", "Chaos Damage:",
		"Critical Hit Chance:", "Attacks per Second:", "Weapon Range:",
		"Armour:", "Evasion Rating:", "Energy Shield:", "Block chance:", "Spirit:",
		"Waystone Tier:", "Map Tier:", "Revives Available:", "Magic Monsters:", "Rare Monsters:",
		"Monster Effectiveness:", "Monster Rarity:",
		"Item Quantity:", "Item Rarity:", "Monster Pack Size:", "Pack Size:", "Waystone Drop Chance:",
		"Area Level:", "Level:", "Stack Size:", "Item Level:", "Cost:", "Cast Time:",
	}
	matched := 0
	for _, line := range lines {
		for _, p := range propPrefixes {
			if strings.HasPrefix(line, p) {
				matched++
				break
			}
		}
	}
	// Treat as a property section if at least half of lines are known key:value properties.
	return matched > 0 && matched*2 >= len(lines)
}

func parseProperties(it *Item, lines []string) {
	ensureWeapon := func() *WeaponStats {
		if it.Weapon == nil {
			it.Weapon = &WeaponStats{}
		}
		return it.Weapon
	}
	ensureDefence := func() *DefenceStats {
		if it.Defence == nil {
			it.Defence = &DefenceStats{}
		}
		return it.Defence
	}
	ensureWaystone := func() *WaystoneStats {
		if it.Waystone == nil {
			it.Waystone = &WaystoneStats{}
		}
		return it.Waystone
	}

	for _, line := range lines {
		switch {
		case isQualityLine(line):
			it.Quality = parseFirstInt(line)
		case strings.HasPrefix(line, "Item Level:"):
			it.ItemLevel = parseFirstInt(line)
		case strings.HasPrefix(line, "Level:") && it.Rarity == RarityGem:
			it.GemLevel = parseFirstInt(line)
		case strings.HasPrefix(line, "Stack Size:"):
			parts := strings.Split(strings.TrimSpace(strings.TrimPrefix(line, "Stack Size:")), "/")
			if len(parts) == 2 {
				it.StackSize = parseFirstInt(parts[0])
				it.MaxStackSize = parseFirstInt(parts[1])
			}
		case strings.HasPrefix(line, "Physical Damage:"):
			if rngs := parseDamageRanges(line); len(rngs) > 0 {
				w := ensureWeapon()
				w.PhysicalDamage = &rngs[0]
			}
		case strings.HasPrefix(line, "Elemental Damage:"):
			if rngs := parseDamageRanges(line); len(rngs) > 0 {
				w := ensureWeapon()
				w.ElementalDamages = append(w.ElementalDamages, rngs...)
			}
		case strings.HasPrefix(line, "Chaos Damage:"):
			if rngs := parseDamageRanges(line); len(rngs) > 0 {
				w := ensureWeapon()
				w.ChaosDamage = &rngs[0]
			}
		case strings.HasPrefix(line, "Critical Hit Chance:"):
			ensureWeapon().CritChance = parseFirstFloat(line)
		case strings.HasPrefix(line, "Attacks per Second:"):
			ensureWeapon().AttacksPerSecond = parseFirstFloat(line)
		case strings.HasPrefix(line, "Armour:"):
			ensureDefence().Armour = parseFirstInt(line)
		case strings.HasPrefix(line, "Evasion Rating:"):
			ensureDefence().Evasion = parseFirstInt(line)
		case strings.HasPrefix(line, "Energy Shield:"):
			ensureDefence().EnergyShield = parseFirstInt(line)
		case strings.HasPrefix(line, "Block chance:"):
			ensureDefence().BlockChance = parseFirstInt(line)
		case strings.HasPrefix(line, "Spirit:"):
			ensureDefence().Spirit = parseFirstInt(line)
		case strings.HasPrefix(line, "Waystone Tier:"), strings.HasPrefix(line, "Map Tier:"):
			ensureWaystone().Tier = parseFirstInt(line)
		case strings.HasPrefix(line, "Item Quantity:"):
			ensureWaystone().ItemQuantity = parseFirstInt(line)
		case strings.HasPrefix(line, "Item Rarity:"):
			ensureWaystone().ItemRarity = parseFirstInt(line)
		case strings.HasPrefix(line, "Monster Pack Size:"), strings.HasPrefix(line, "Pack Size:"):
			ensureWaystone().PackSize = parseFirstInt(line)
		case strings.HasPrefix(line, "Waystone Drop Chance:"):
			ensureWaystone().DropChance = parseFirstInt(line)
		case strings.HasPrefix(line, "Revives Available:"):
			ensureWaystone().Revives = parseFirstInt(line)
		case strings.HasPrefix(line, "Monster Effectiveness:"), strings.HasPrefix(line, "Magic Monsters:"):
			ensureWaystone().MonsterEffectiveness = parseFirstInt(line)
		case strings.HasPrefix(line, "Monster Rarity:"), strings.HasPrefix(line, "Rare Monsters:"):
			ensureWaystone().MonsterRarity = parseFirstInt(line)
		}
	}
}

func isGrantedSkillSection(lines []string) bool {
	if len(lines) == 0 {
		return false
	}
	for _, l := range lines {
		if !strings.HasPrefix(l, "Grants Skill:") {
			return false
		}
	}
	return true
}

func isHelpOrFlavourSection(lines []string) bool {
	if len(lines) == 0 {
		return true
	}
	first := lines[0]
	skipPrefixes := []string{
		"Place into ",
		"Right click ",
		"Can be used ",
		"Shift click ",
		"Requires Completion ",
		"Note:",
	}
	for _, p := range skipPrefixes {
		if strings.HasPrefix(first, p) {
			return true
		}
	}
	return false
}

func sectionHasModTags(lines []string) bool {
	for _, l := range lines {
		if (strings.HasPrefix(l, "{") && strings.HasSuffix(l, "}")) ||
			strings.HasSuffix(l, "(implicit)") ||
			strings.HasSuffix(l, "(enchant)") ||
			strings.HasSuffix(l, "(rune)") ||
			strings.HasSuffix(l, "(fractured)") ||
			strings.HasSuffix(l, "(desecrated)") {
			return true
		}
	}
	return false
}

func parseModSection(it *Item, lines []string) bool {
	currentTier := 0
	pendingKind := ModExplicit
	addedExplicit := false
	for _, rawLine := range lines {
		// Handle Ctrl+Alt+C advanced modifier header lines:
		// e.g. { Prefix Modifier "Tyrannical" (Tier: 2) — Damage, Physical, Attack }
		// e.g. { Implicit Modifier — Caster, Speed }
		// e.g. { Unique Modifier — Damage, Chaos — 20% Increased }
		if strings.HasPrefix(rawLine, "{") && strings.HasSuffix(rawLine, "}") {
			if m := reAdvModHeader.FindStringSubmatch(rawLine); len(m) == 2 {
				if t, err := strconv.Atoi(m[1]); err == nil {
					currentTier = t
				}
			}
			lower := strings.ToLower(rawLine)
			switch {
			case strings.Contains(lower, "implicit modifier"):
				pendingKind = ModImplicit
			case strings.Contains(lower, "enchant modifier"):
				pendingKind = ModEnchant
			case strings.Contains(lower, "rune modifier"), strings.Contains(lower, "augment modifier"):
				pendingKind = ModRune
			case strings.Contains(lower, "fractured modifier"):
				pendingKind = ModFractured
			case strings.Contains(lower, "desecrated modifier"):
				pendingKind = ModDesecrated
			default:
				pendingKind = ModExplicit
			}
			continue
		}

		kind := pendingKind
		cleaned := rawLine
		switch {
		case strings.HasSuffix(cleaned, "(implicit)"):
			kind = ModImplicit
			cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "(implicit)"))
		case strings.HasSuffix(cleaned, "(enchant)"):
			kind = ModEnchant
			cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "(enchant)"))
		case strings.HasSuffix(cleaned, "(rune)"):
			kind = ModRune
			cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "(rune)"))
		case strings.HasSuffix(cleaned, "(fractured)"):
			kind = ModFractured
			cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "(fractured)"))
		case strings.HasSuffix(cleaned, "(desecrated)"):
			kind = ModDesecrated
			cleaned = strings.TrimSpace(strings.TrimSuffix(cleaned, "(desecrated)"))
		}

		// Strip Ctrl+Alt+C "— Unscalable Value" annotations and inline roll ranges:
		// "62(60-80)% increased Armour" -> "62% increased Armour"
		// "+11(10-15) to Strength"      -> "+11 to Strength"
		cleaned = strings.TrimSpace(reUnscalableSuf.ReplaceAllString(cleaned, ""))
		cleaned = reInlineRoll.ReplaceAllString(cleaned, "$1")

		values := extractValues(cleaned)

		it.Mods = append(it.Mods, Mod{
			Kind:    kind,
			Text:    cleaned,
			RawLine: rawLine,
			Values:  values,
			Tier:    currentTier,
		})
		if kind == ModExplicit {
			addedExplicit = true
		}
		currentTier = 0
		pendingKind = ModExplicit
	}
	return addedExplicit
}

func extractValues(text string) []float64 {
	// If the line uses a range in parentheses like "+(12–18)%", average the range.
	if m := reRollRange.FindStringSubmatch(text); len(m) == 3 {
		lo, err1 := strconv.ParseFloat(m[1], 64)
		hi, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil {
			return []float64{(lo + hi) / 2.0}
		}
	}

	matches := reNumber.FindAllString(text, -1)
	if len(matches) == 0 {
		return nil
	}
	vals := make([]float64, 0, len(matches))
	for _, s := range matches {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			vals = append(vals, v)
		}
	}
	return vals
}

func parseDamageRanges(line string) []DamageRange {
	matches := reDamageRange.FindAllStringSubmatch(line, -1)
	out := make([]DamageRange, 0, len(matches))
	for _, m := range matches {
		lo, err1 := strconv.ParseFloat(m[1], 64)
		hi, err2 := strconv.ParseFloat(m[2], 64)
		if err1 == nil && err2 == nil {
			out = append(out, DamageRange{Min: lo, Max: hi})
		}
	}
	return out
}

func parseFirstInt(line string) int {
	m := reNumber.FindString(line)
	if m == "" {
		return 0
	}
	v, _ := strconv.Atoi(strings.TrimPrefix(m, "+"))
	return v
}

func parseFirstFloat(line string) float64 {
	m := reNumber.FindString(line)
	if m == "" {
		return 0
	}
	v, _ := strconv.ParseFloat(m, 64)
	return v
}
