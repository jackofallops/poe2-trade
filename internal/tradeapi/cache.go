package tradeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const DefaultCacheTTL = 24 * time.Hour

// DataBundle holds all cached /api/trade2/data/* metadata.
type DataBundle struct {
	Leagues []League      `json:"leagues"`
	Stats   []StatGroup   `json:"stats"`
	Items   []ItemGroup   `json:"items"`
	Static  []StaticGroup `json:"static"`
}

// DataCache manages on-disk JSON caching of GGG trade2 metadata.
type DataCache struct {
	dir string
	ttl time.Duration
}

// NewDataCache creates a DataCache in dir. If dir is empty, uses os.UserCacheDir()/poe2-trade.
func NewDataCache(dir string, ttl time.Duration) (*DataCache, error) {
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return nil, fmt.Errorf("resolve user cache dir: %w", err)
		}
		dir = filepath.Join(base, "poe2-trade")
	}
	if ttl <= 0 {
		ttl = DefaultCacheTTL
	}
	return &DataCache{dir: dir, ttl: ttl}, nil
}

// Dir returns the cache directory path.
func (dc *DataCache) Dir() string {
	return dc.dir
}

// LoadOrFetch returns cached data if fresh, or fetches from the API and writes to disk.
// Set forceRefresh=true to always fetch fresh metadata.
func (dc *DataCache) LoadOrFetch(ctx context.Context, client *Client, forceRefresh bool) (*DataBundle, error) {
	if err := os.MkdirAll(dc.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	bundle := &DataBundle{}
	var err error

	bundle.Leagues, err = loadOrFetchFile(dc, "leagues.json", forceRefresh, func() ([]League, error) {
		return client.GetLeagues(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("leagues: %w", err)
	}

	bundle.Stats, err = loadOrFetchFile(dc, "stats.json", forceRefresh, func() ([]StatGroup, error) {
		return client.GetStats(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("stats: %w", err)
	}

	bundle.Items, err = loadOrFetchFile(dc, "items.json", forceRefresh, func() ([]ItemGroup, error) {
		return client.GetItems(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("items: %w", err)
	}

	bundle.Static, err = loadOrFetchFile(dc, "static.json", forceRefresh, func() ([]StaticGroup, error) {
		return client.GetStatic(ctx)
	})
	if err != nil {
		return nil, fmt.Errorf("static: %w", err)
	}

	return bundle, nil
}

// LoadStatsFromDisk reads cached stats.json without making network requests.
func (dc *DataCache) LoadStatsFromDisk() ([]StatGroup, error) {
	var stats []StatGroup
	path := filepath.Join(dc.dir, "stats.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &stats); err != nil {
		return nil, err
	}
	return stats, nil
}

// LoadStaticFromDisk reads cached static.json without making network requests.
func (dc *DataCache) LoadStaticFromDisk() ([]StaticGroup, error) {
	var groups []StaticGroup
	path := filepath.Join(dc.dir, "static.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &groups); err != nil {
		return nil, err
	}
	return groups, nil
}

func loadOrFetchFile[T any](dc *DataCache, filename string, force bool, fetch func() (T, error)) (T, error) {
	var zero T
	path := filepath.Join(dc.dir, filename)

	if !force {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < dc.ttl {
			if raw, err := os.ReadFile(path); err == nil {
				var val T
				if err := json.Unmarshal(raw, &val); err == nil {
					return val, nil
				}
			}
		}
	}

	val, err := fetch()
	if err != nil {
		return zero, err
	}

	raw, err := json.Marshal(val)
	if err != nil {
		return zero, err
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		return zero, fmt.Errorf("write cache %s: %w", filename, err)
	}
	return val, nil
}
