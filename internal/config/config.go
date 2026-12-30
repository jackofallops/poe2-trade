package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/jackofallops/poe2-trade/internal/logwatch"
)

// Config holds persistent user settings for the poe2-trade desktop overlay.
type Config struct {
	League           string  `json:"league"`
	Status           string  `json:"status"`
	RollTolerance    float64 `json:"roll_tolerance"`
	PreferPseudo     bool    `json:"prefer_pseudo"`
	AutoSearchOnCopy bool    `json:"auto_search_on_copy"`
	AutoHideOnBlur   bool    `json:"auto_hide_on_blur"`
	AlwaysOnTop      bool    `json:"always_on_top"`
	DebugMode        bool    `json:"debug_mode"`
	ResultLimit      int     `json:"result_limit"`
	SessionID        string  `json:"session_id,omitempty"`
	LogPath          string  `json:"log_path,omitempty"`
}

// Default returns sensible out-of-the-box settings.
func Default() Config {
	return Config{
		League:           "", // auto-selects the current challenge league on startup
		Status:           "available",
		RollTolerance:    0.85,
		PreferPseudo:     true,
		AutoSearchOnCopy: true,
		AutoHideOnBlur:   true,
		AlwaysOnTop:      true,
		ResultLimit:      10,
		LogPath:          logwatch.DetectLogPath(),
	}
}

// DefaultPath returns the OS-appropriate config file path.
func DefaultPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "poe2-trade", "config.json"), nil
}

// Load reads Config from path, returning Default() if the file does not exist yet.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return cfg, err
		}
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return cfg, nil
		}
		return cfg, fmt.Errorf("read config: %w", err)
	}

	if err := json.Unmarshal(raw, &cfg); err != nil {
		return Default(), fmt.Errorf("parse config: %w", err)
	}
	if cfg.ResultLimit <= 0 {
		cfg.ResultLimit = 10
	}
	if cfg.Status == "" {
		cfg.Status = "available"
	}
	return cfg, nil
}

// Save writes Config to path atomically.
func Save(path string, cfg Config) error {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o600)
}
