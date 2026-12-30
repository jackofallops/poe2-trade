package overlay

import (
	"testing"

	"github.com/jackofallops/poe2-trade/internal/config"
	"github.com/jackofallops/poe2-trade/internal/matcher"
	"github.com/jackofallops/poe2-trade/internal/tradeapi"
)

func TestParseItemTextBuildsToggleableMods(t *testing.T) {
	svc := &Service{
		cfg: config.Default(),
		statIndex: matcher.NewIndex([]tradeapi.StatGroup{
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
				},
			},
		}),
	}

	raw := `Item Class: Rings
Rarity: Rare
Viper Coil
Sapphire Ring
--------
Item Level: 80
--------
+28% to Cold Resistance (implicit)
--------
+92 to maximum Life
+35% to Fire Resistance`

	view, err := svc.ParseItemText(raw)
	if err != nil {
		t.Fatalf("ParseItemText failed: %v", err)
	}
	if view.Item.Name != "Viper Coil" {
		t.Fatalf("expected Viper Coil, got %q", view.Item.Name)
	}
	// Expect 1 pseudo (total elemental res, enabled) + 3 individual mods (life enabled, cold/fire disabled because replaced by pseudo)
	if len(view.Mods) != 4 {
		t.Fatalf("expected 4 mod rows, got %d: %+v", len(view.Mods), view.Mods)
	}
	if !view.Mods[0].IsPseudo || !view.Mods[0].Enabled {
		t.Errorf("expected pseudo mod enabled first, got %+v", view.Mods[0])
	}
	if view.Mods[1].Enabled {
		t.Errorf("expected cold res disabled when replaced by pseudo, got %+v", view.Mods[1])
	}
	if !view.Mods[2].Enabled {
		t.Errorf("expected life mod enabled, got %+v", view.Mods[2])
	}
}
