package pricing

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// CacheOptions configures the bounded local pricing cache.
type CacheOptions struct {
	Dir             string
	RefreshInterval time.Duration
	StaleAfter      time.Duration
	MaxBytes        int64
}

func (o CacheOptions) withDefaults() CacheOptions {
	if o.Dir == "" {
		o.Dir = defaultCacheDir()
	}
	if o.RefreshInterval <= 0 {
		o.RefreshInterval = 24 * time.Hour
	}
	if o.StaleAfter <= 0 {
		o.StaleAfter = 7 * 24 * time.Hour
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = 32 << 20 // 32 MiB
	}
	return o
}

func defaultCacheDir() string {
	if xdg := os.Getenv("XDG_CACHE_HOME"); xdg != "" {
		return filepath.Join(xdg, "kubepulse", "pricing")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "kubepulse-pricing")
	}
	return filepath.Join(home, ".cache", "kubepulse", "pricing")
}

// Cache stores provider catalogs on disk for offline operation.
type Cache struct {
	opts CacheOptions
	mu   sync.Mutex
}

func NewCache(opts CacheOptions) *Cache {
	return &Cache{opts: opts.withDefaults()}
}

func (c *Cache) Path(provider string) string {
	return filepath.Join(c.opts.Dir, provider+".json")
}

func (c *Cache) Dir() string { return c.opts.Dir }

func (c *Cache) Save(provider string, cat Catalog) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := os.MkdirAll(c.opts.Dir, 0o755); err != nil {
		return err
	}
	if cat.SchemaVersion == 0 {
		cat.SchemaVersion = CatalogSchemaVersion
	}
	if cat.UpdatedAt.IsZero() {
		cat.UpdatedAt = time.Now().UTC()
	}
	b, err := json.MarshalIndent(cat, "", "  ")
	if err != nil {
		return err
	}
	if int64(len(b)) > c.opts.MaxBytes {
		return fmt.Errorf("pricing catalog for %s exceeds cache bound (%d bytes)", provider, c.opts.MaxBytes)
	}
	tmp := c.Path(provider) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, c.Path(provider))
}

func (c *Cache) Load(provider string) (Catalog, CacheMeta, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	meta := CacheMeta{Provider: provider, Path: c.Path(provider)}
	b, err := os.ReadFile(meta.Path)
	if err != nil {
		return Catalog{}, meta, err
	}
	if int64(len(b)) > c.opts.MaxBytes {
		return Catalog{}, meta, fmt.Errorf("cached catalog for %s exceeds bound", provider)
	}
	var cat Catalog
	if err := json.Unmarshal(b, &cat); err != nil {
		return Catalog{}, meta, fmt.Errorf("parse cached catalog %s: %w", provider, err)
	}
	meta.UpdatedAt = cat.UpdatedAt
	meta.Age = time.Since(cat.UpdatedAt)
	meta.Stale = meta.Age > c.opts.StaleAfter
	meta.NeedsRefresh = meta.Age > c.opts.RefreshInterval
	meta.OfferCount = len(cat.Offers)
	if cat.SchemaVersion != 0 && cat.SchemaVersion != CatalogSchemaVersion {
		meta.Notes = append(meta.Notes, fmt.Sprintf("schema version %d differs from %d", cat.SchemaVersion, CatalogSchemaVersion))
	}
	for i := range cat.Offers {
		if cat.Offers[i].Source == "" {
			cat.Offers[i].Source = SourceCache
		}
	}
	return cat, meta, nil
}

// LoadMerged loads one or more provider caches. Offline-friendly.
func (c *Cache) LoadMerged(providers ...string) (Catalog, []CacheMeta, error) {
	out := Catalog{SchemaVersion: CatalogSchemaVersion}
	var metas []CacheMeta
	var lastErr error
	for _, p := range providers {
		cat, meta, err := c.Load(p)
		metas = append(metas, meta)
		if err != nil {
			lastErr = err
			meta.Notes = append(meta.Notes, err.Error())
			continue
		}
		out.Offers = append(out.Offers, cat.Offers...)
		out.Sources = append(out.Sources, p)
		out.Notes = append(out.Notes, cat.Notes...)
		if out.Currency == "" {
			out.Currency = cat.Currency
		}
		if cat.UpdatedAt.After(out.UpdatedAt) {
			out.UpdatedAt = cat.UpdatedAt
		}
		if meta.Stale {
			out.Notes = append(out.Notes, "stale pricing cache for "+p+" (age "+meta.Age.Round(time.Minute).String()+")")
		}
	}
	if len(out.Offers) == 0 {
		if lastErr != nil {
			return out, metas, lastErr
		}
		return out, metas, fmt.Errorf("no cached pricing catalogs found")
	}
	return out, metas, nil
}

// CacheMeta describes cache freshness for CLI/reporting.
type CacheMeta struct {
	Provider     string        `json:"provider"`
	Path         string        `json:"path"`
	UpdatedAt    time.Time     `json:"updatedAt,omitempty"`
	Age          time.Duration `json:"age"`
	Stale        bool          `json:"stale"`
	NeedsRefresh bool          `json:"needsRefresh"`
	OfferCount   int           `json:"offerCount"`
	Notes        []string      `json:"notes,omitempty"`
}

func (c *Cache) Options() CacheOptions { return c.opts }
