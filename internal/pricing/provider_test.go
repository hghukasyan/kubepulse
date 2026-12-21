package pricing

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestHetznerFixtureParseAndValidate(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := ParseHetznerServerTypes(body, false)
	if err != nil {
		t.Fatal(err)
	}
	if problems := ValidateCatalog(cat); len(problems) > 0 {
		t.Fatalf("%v", problems)
	}
	if len(cat.Offers) < 3 {
		t.Fatalf("offers=%d", len(cat.Offers))
	}
	found := false
	for _, o := range cat.Offers {
		if o.InstanceType == "cpx11" && o.Region == "fsn1" {
			found = true
			if o.Currency != "EUR" || o.Hourly <= 0 {
				t.Fatalf("%+v", o)
			}
		}
	}
	if !found {
		t.Fatal("cpx11/fsn1 missing")
	}
}

func TestDigitalOceanFixtureParse(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "digitalocean_sizes.json"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := ParseDigitalOceanSizes(body)
	if err != nil {
		t.Fatal(err)
	}
	if problems := ValidateCatalog(cat); len(problems) > 0 {
		t.Fatalf("%v", problems)
	}
	if cat.Currency != "USD" {
		t.Fatal(cat.Currency)
	}
}

func TestProviderFetchFromFixture(t *testing.T) {
	ctx := context.Background()
	h := NewHetzner(HetznerOptions{FixturePath: filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json")})
	cat, err := h.Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat.Offers) == 0 {
		t.Fatal("empty")
	}
	d := NewDigitalOcean(DigitalOceanOptions{FixturePath: filepath.Join("..", "..", "testdata", "pricing", "digitalocean_sizes.json")})
	cat2, err := d.Fetch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cat2.Offers) == 0 {
		t.Fatal("empty do")
	}
}

func TestCacheStaleAndOffline(t *testing.T) {
	dir := t.TempDir()
	cache := NewCache(CacheOptions{Dir: dir, RefreshInterval: time.Hour, StaleAfter: 2 * time.Hour})
	cat := Catalog{
		SchemaVersion: CatalogSchemaVersion,
		UpdatedAt:     time.Now().UTC().Add(-3 * time.Hour),
		Currency:      "EUR",
		Offers: []Offer{{
			Provider: "hetzner", InstanceType: "cpx11", Region: "fsn1",
			Hourly: MoneyFromFloat(0.01), Currency: "EUR", Billing: BillingHourly, Source: SourceProviderCatalog,
		}},
	}
	if err := cache.Save("hetzner", cat); err != nil {
		t.Fatal(err)
	}
	loaded, meta, err := cache.Load("hetzner")
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Stale || !meta.NeedsRefresh {
		t.Fatalf("meta=%+v", meta)
	}
	if len(loaded.Offers) != 1 {
		t.Fatal(loaded)
	}
}

func TestStubProvidersRegistered(t *testing.T) {
	reg := DefaultRegistry(ProviderOptions{})
	for _, name := range []string{"aws", "azure", "gcp", "vultr", "ovhcloud", "hetzner", "digitalocean", "manual"} {
		if _, ok := reg.Get(name); !ok {
			t.Fatalf("missing %s", name)
		}
	}
	_, err := StubProvider{ProviderName: "aws"}.Fetch(context.Background())
	if err == nil {
		t.Fatal("stub must error")
	}
}
