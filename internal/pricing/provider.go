package pricing

import (
	"context"
	"fmt"
	"sort"
	"sync"
)

// Provider fetches normalized instance pricing from an official catalog or API.
// Implementations must never receive Kubernetes workload data.
type Provider interface {
	Name() string
	Fetch(ctx context.Context) (Catalog, error)
}

// Registry holds named pricing providers.
type Registry struct {
	mu   sync.RWMutex
	by   map[string]Provider
	order []string
}

func NewRegistry() *Registry {
	return &Registry{by: map[string]Provider{}}
}

func (r *Registry) Register(p Provider) {
	if p == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	name := p.Name()
	if _, ok := r.by[name]; !ok {
		r.order = append(r.order, name)
		sort.Strings(r.order)
	}
	r.by[name] = p
}

func (r *Registry) Get(name string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.by[name]
	return p, ok
}

func (r *Registry) Names() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := append([]string{}, r.order...)
	return out
}

func (r *Registry) Fetch(ctx context.Context, names ...string) (Catalog, error) {
	if len(names) == 0 {
		names = r.Names()
	}
	out := Catalog{SchemaVersion: CatalogSchemaVersion}
	var errs []string
	for _, name := range names {
		p, ok := r.Get(name)
		if !ok {
			errs = append(errs, "unknown provider "+name)
			continue
		}
		cat, err := p.Fetch(ctx)
		if err != nil {
			errs = append(errs, name+": "+err.Error())
			continue
		}
		out.Offers = append(out.Offers, cat.Offers...)
		out.Sources = append(out.Sources, name)
		out.Notes = append(out.Notes, cat.Notes...)
		if out.Currency == "" {
			out.Currency = cat.Currency
		} else if cat.Currency != "" && !SameCurrency(out.Currency, cat.Currency) {
			out.Notes = append(out.Notes, fmt.Sprintf("provider %s uses currency %s; catalogs are kept separate and not mixed", name, cat.Currency))
		}
		if cat.UpdatedAt.After(out.UpdatedAt) {
			out.UpdatedAt = cat.UpdatedAt
		}
	}
	if len(out.Offers) == 0 && len(errs) > 0 {
		return out, fmt.Errorf("pricing fetch failed: %v", errs)
	}
	for _, e := range errs {
		out.Notes = append(out.Notes, e)
	}
	return out, nil
}

// StubProvider reserves an extension point without enabling live fetches.
type StubProvider struct {
	ProviderName string
	Message      string
}

func (s StubProvider) Name() string { return s.ProviderName }

func (s StubProvider) Fetch(ctx context.Context) (Catalog, error) {
	msg := s.Message
	if msg == "" {
		msg = s.ProviderName + " pricing is not implemented in this MVP; extension point only"
	}
	return Catalog{}, fmt.Errorf("%s", msg)
}

// DefaultRegistry returns Hetzner, DigitalOcean, manual, and reserved stubs.
func DefaultRegistry(opts ProviderOptions) *Registry {
	r := NewRegistry()
	r.Register(NewHetzner(opts.Hetzner))
	r.Register(NewDigitalOcean(opts.DigitalOcean))
	r.Register(NewManual(opts.ManualPath))
	for _, name := range []string{"aws", "azure", "gcp", "vultr", "ovhcloud"} {
		r.Register(StubProvider{ProviderName: name})
	}
	return r
}

// ProviderOptions configures live providers.
type ProviderOptions struct {
	Hetzner      HetznerOptions
	DigitalOcean DigitalOceanOptions
	ManualPath   string
}
