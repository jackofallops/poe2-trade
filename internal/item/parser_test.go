package item

import (
	"math"
	"testing"
)

func TestParseRareQuarterstaff(t *testing.T) {
	raw := `Item Class: Quarterstaves
Rarity: Rare
Gale Branch
Barrier Quarterstaff
--------
Quality: +20% (augmented)
Physical Damage: 62-185 (augmented)
Critical Hit Chance: 6.50%
Attacks per Second: 1.35
--------
Requirements:
Level: 58
Dexterity: 98
Intelligence: 41
--------
Sockets: S S
--------
Item Level: 68
--------
+15% to Block chance (implicit)
--------
140% increased Physical Damage
Adds 14 to 28 Physical Damage
+22 to Dexterity
+15% to Attack Speed
+32 to Accuracy Rating`

	it, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if it.ItemClass != "Quarterstaves" || it.Rarity != RarityRare {
		t.Errorf("unexpected class/rarity: %q / %q", it.ItemClass, it.Rarity)
	}
	if it.Name != "Gale Branch" || it.BaseType != "Barrier Quarterstaff" {
		t.Errorf("unexpected name/base: %q / %q", it.Name, it.BaseType)
	}
	if it.Quality != 20 || it.ItemLevel != 68 || it.Sockets != 2 {
		t.Errorf("unexpected quality/ilvl/sockets: %d/%d/%d", it.Quality, it.ItemLevel, it.Sockets)
	}
	if it.Requirements.Level != 58 || it.Requirements.Dexterity != 98 || it.Requirements.Intelligence != 41 {
		t.Errorf("unexpected requirements: %+v", it.Requirements)
	}
	if it.Weapon == nil {
		t.Fatalf("expected weapon stats")
	}
	expectedPDPS := ((62.0 + 185.0) / 2.0) * 1.35
	if math.Abs(it.Weapon.PDPS()-expectedPDPS) > 0.01 {
		t.Errorf("expected PDPS %.2f, got %.2f", expectedPDPS, it.Weapon.PDPS())
	}
	if len(it.Mods) != 6 {
		t.Fatalf("expected 6 mods, got %d: %+v", len(it.Mods), it.Mods)
	}
	if it.Mods[0].Kind != ModImplicit || it.Mods[0].Text != "+15% to Block chance" {
		t.Errorf("unexpected implicit mod: %+v", it.Mods[0])
	}
	if it.Mods[2].Kind != ModExplicit || len(it.Mods[2].Values) != 2 || it.Mods[2].Values[0] != 14 || it.Mods[2].Values[1] != 28 {
		t.Errorf("unexpected adds phys mod: %+v", it.Mods[2])
	}
}

func TestParseWaystone(t *testing.T) {
	raw := `Item Class: Waystones
Rarity: Rare
Gorgon's Tower
Waystone (Tier 15)
================================================
Waystone Tier: 15
Item Level: 82
================================================
Area is inhabited by Valako's chosen
Monsters deal 18% increased Damage
================================================
Item Quantity: +68%
Item Rarity: +35%
Waystone Drop Chance: +50%
================================================
Corrupted
================================================
Requires Completion of previous tiers`

	it, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if it.Waystone == nil || it.Waystone.Tier != 15 || it.Waystone.ItemQuantity != 68 || it.Waystone.DropChance != 50 {
		t.Fatalf("unexpected waystone stats: %+v", it.Waystone)
	}
	if !it.Corrupted {
		t.Errorf("expected Corrupted=true")
	}
	if len(it.Mods) != 2 {
		t.Fatalf("expected 2 mods, got %d", len(it.Mods))
	}
}

func TestParseCurrencyAndAdvancedMods(t *testing.T) {
	currRaw := `Item Class: Stackable Currency
Rarity: Currency
Divine Orb
--------
Stack Size: 4/20
--------
Right click this item then left click a magic, rare or unique item to apply it.`

	it, err := Parse(currRaw)
	if err != nil {
		t.Fatalf("Parse currency failed: %v", err)
	}
	if it.Rarity != RarityCurrency || it.BaseType != "Divine Orb" || it.StackSize != 4 || it.MaxStackSize != 20 {
		t.Errorf("unexpected currency item: %+v", it)
	}
	if len(it.Mods) != 0 {
		t.Errorf("expected 0 mods on currency, got %d", len(it.Mods))
	}

	advRaw := `Item Class: Rings
Rarity: Rare
Viper Coil
Sapphire Ring
--------
Item Level: 80
--------
+28% to Cold Resistance (implicit)
--------
{ Prefix Modifier "Vigorous" (Tier: 1) — Life }
+92 to maximum Life`

	adv, err := Parse(advRaw)
	if err != nil {
		t.Fatalf("Parse advanced failed: %v", err)
	}
	if len(adv.Mods) != 2 {
		t.Fatalf("expected 2 mods, got %d", len(adv.Mods))
	}
	if adv.Mods[1].Tier != 1 || adv.Mods[1].Text != "+92 to maximum Life" {
		t.Errorf("unexpected advanced mod: %+v", adv.Mods[1])
	}
}

func TestParseUniqueShieldWithInlineRollsAndFlavourText(t *testing.T) {
	raw := `Item Class: Shields
Rarity: Unique
Wulfsbane
Painted Tower Shield
--------
Block chance: 25%
Armour: 49 (augmented)
--------
Sockets: S
--------
Item Level: 12
--------
Grants Skill: Raise Shield
--------
62(60-80)% increased Armour
+11(10-15) to Strength
4(3-5) Life Regeneration per second
20% reduced Stun Threshold
Stun Threshold is Doubled while Blocking — Unscalable Value
--------
Praetor Draven knew his only chance to subjugate
the Ezomytes was to catch them unaware.
--------
Corrupted`

	it, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if it.Rarity != RarityUnique || it.Name != "Wulfsbane" || it.Sockets != 1 || !it.Corrupted {
		t.Errorf("unexpected header/flags: rarity=%q name=%q sockets=%d corrupted=%v", it.Rarity, it.Name, it.Sockets, it.Corrupted)
	}
	if len(it.GrantedSkills) != 1 || it.GrantedSkills[0] != "Raise Shield" {
		t.Errorf("unexpected granted skills: %+v", it.GrantedSkills)
	}
	if len(it.FlavourText) != 2 {
		t.Errorf("expected 2 flavour text lines, got %d: %+v", len(it.FlavourText), it.FlavourText)
	}
	if len(it.Mods) != 5 {
		t.Fatalf("expected 5 explicit mods (excluding flavour & granted skill), got %d: %+v", len(it.Mods), it.Mods)
	}
	if it.Mods[0].Text != "62% increased Armour" || len(it.Mods[0].Values) != 1 || it.Mods[0].Values[0] != 62 {
		t.Errorf("expected cleaned inline roll 62%% increased Armour, got %+v", it.Mods[0])
	}
	if it.Mods[1].Text != "+11 to Strength" || it.Mods[1].Values[0] != 11 {
		t.Errorf("expected +11 to Strength, got %+v", it.Mods[1])
	}
	if it.Mods[4].Text != "Stun Threshold is Doubled while Blocking" {
		t.Errorf("expected unscalable suffix stripped, got %q", it.Mods[4].Text)
	}
}

func TestParseWaystoneWithRevivesAndBaseTierFallback(t *testing.T) {
	raw := `Item Class: Waystones
Rarity: Rare
Pain Gambit
Waystone (Tier 15)
--------
Waystone Tier: 15
Revives Available: 1
Magic Monsters: +35%
Rare Monsters: +40%
Monster Pack Size: +24%
Item Rarity: +85%
--------
Item Level: 81
--------
Monsters deal 25% increased Damage`

	it, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if it.Waystone == nil || it.Waystone.Tier != 15 || it.Waystone.ItemRarity != 85 || it.Waystone.PackSize != 24 || it.Waystone.Revives != 1 || it.Waystone.MonsterEffectiveness != 35 || it.Waystone.MonsterRarity != 40 {
		t.Fatalf("unexpected waystone stats: %+v", it.Waystone)
	}
}

func TestParseUniqueRingWithCatalystQualityAndAdvMods(t *testing.T) {
	raw := `Item Class: Rings
Rarity: Unique
Evergrasping Ring
Pearl Ring
--------
Quality (Chaos Modifiers): +20% (augmented)
--------
Item Level: 79
--------
Requires: Level 32
--------
{ Implicit Modifier — Caster, Speed }
8(7-10)% increased Cast Speed
--------
{ Unique Modifier — Mana }
+90(60-100) to maximum Mana
{ Unique Modifier — Damage, Chaos — 20% Increased }
Allies in your Presence Gain 25(15-25)% of Damage as Extra Chaos Damage
{ Unique Modifier — Damage, Chaos — 20% Increased }
Enemies in your Presence Gain 6(6-12)% of Damage as Extra Chaos Damage
--------
Power comes to those who seek
Death comes to those who reach`

	it, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if it.Quality != 20 || it.ItemLevel != 79 || it.Requirements.Level != 32 {
		t.Errorf("unexpected quality/ilvl/req: q=%d ilvl=%d reqLvl=%d", it.Quality, it.ItemLevel, it.Requirements.Level)
	}
	if len(it.Mods) != 4 {
		t.Fatalf("expected 4 mods (1 implicit + 3 explicit), got %d: %+v", len(it.Mods), it.Mods)
	}
	if it.Mods[0].Kind != ModImplicit || it.Mods[0].Text != "8% increased Cast Speed" {
		t.Errorf("unexpected implicit mod: %+v", it.Mods[0])
	}
	if it.Mods[1].Kind != ModExplicit || it.Mods[1].Text != "+90 to maximum Mana" {
		t.Errorf("unexpected explicit mod[1]: %+v", it.Mods[1])
	}
	if len(it.FlavourText) != 2 || it.FlavourText[0] != "Power comes to those who seek" {
		t.Errorf("unexpected flavour text: %+v", it.FlavourText)
	}
}
