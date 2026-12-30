package config

import (
	"path/filepath"
	"testing"
)

func TestConfigRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config.json")

	// Missing file returns defaults
	def, err := Load(p)
	if err != nil {
		t.Fatalf("Load missing file failed: %v", err)
	}
	if def.RollTolerance != 0.85 || !def.PreferPseudo || !def.AlwaysOnTop {
		t.Errorf("unexpected defaults: %+v", def)
	}

	def.League = "Conquerors of Wraeclast"
	def.RollTolerance = 0.90
	def.AlwaysOnTop = false
	if err := Save(p, def); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	loaded, err := Load(p)
	if err != nil {
		t.Fatalf("Load saved file failed: %v", err)
	}
	if loaded.League != "Conquerors of Wraeclast" || loaded.RollTolerance != 0.90 || loaded.AlwaysOnTop {
		t.Errorf("round-trip mismatch: %+v", loaded)
	}
}
