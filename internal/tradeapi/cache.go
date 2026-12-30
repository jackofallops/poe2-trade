package tradeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const DefaultCacheTTL = 24 * time.Hour

// DataBundle holds cached /api/trade2/data/* metadata.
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

// LoadOrFetch returns cached data if fresh, or fetches all 4 metadata endpoints in parallel
// and writes them atomically to disk.
func (dc *DataCache) LoadOrFetch(ctx context.Context, client *Client, forceRefresh bool) (*DataBundle, error) {
	return dc.loadConcurrent(ctx, client, forceRefresh, true)
}

// LoadCoreOrFetch loads/fetches only the 3 endpoints needed by the overlay (leagues, stats, static),
// skipping items.json to save startup RAM and parse time.
func (dc *DataCache) LoadCoreOrFetch(ctx context.Context, client *Client, forceRefresh bool) (*DataBundle, error) {
	return dc.loadConcurrent(ctx, client, forceRefresh, false)
}

func (dc *DataCache) loadConcurrent(ctx context.Context, client *Client, forceRefresh, includeItems bool) (*DataBundle, error) {
	if err := os.MkdirAll(dc.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache dir: %w", err)
	}

	bundle := &DataBundle{}
	var (
		wg      sync.WaitGroup
		errMu   sync.Mutex
		firstEr error
	)
	recordErr := func(label string, err error) {
		if err == nil {
			return
		}
		errMu.Lock()
		if firstEr == nil {
			firstEr = fmt.Errorf("%s: %w", label, err)
		}
		errMu.Unlock()
	}

	wg.Add(3)
	go func() {
		defer wg.Done()
		v, err := loadOrFetchFile(dc, "leagues.json", forceRefresh, func() ([]League, error) {
			return client.GetLeagues(ctx)
		})
		if err != nil {
			recordErr("leagues", err)
			return
		}
		bundle.Leagues = v
	}()

	go func() {
		defer wg.Done()
		v, err := loadOrFetchFile(dc, "stats.json", forceRefresh, func() ([]StatGroup, error) {
			return client.GetStats(ctx)
		})
		if err != nil {
			recordErr("stats", err)
			return
		}
		bundle.Stats = v
	}()

	go func() {
		defer wg.Done()
		v, err := loadOrFetchFile(dc, "static.json", forceRefresh, func() ([]StaticGroup, error) {
			return client.GetStatic(ctx)
		})
		if err != nil {
			recordErr("static", err)
			return
		}
		bundle.Static = v
	}()

	if includeItems {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := loadOrFetchFile(dc, "items.json", forceRefresh, func() ([]ItemGroup, error) {
				return client.GetItems(ctx)
			})
			if err != nil {
				recordErr("items", err)
				return
			}
			bundle.Items = v
		}()
	}

	wg.Wait()
	if firstEr != nil {
		return nil, firstEr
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
	if err := writeFileAtomic(path, raw, 0o644); err != nil {
		return zero, fmt.Errorf("write cache %s: %w", filename, err)
	}
	return val, nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return err
	}
	return nil
}
