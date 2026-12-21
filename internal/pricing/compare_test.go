package pricing

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompareEquivalentsCrossProvider(t *testing.T) {
	hBody, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		t.Fatal(err)
	}
	dBody, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "digitalocean_sizes.json"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := ParseHetznerServerTypes(hBody, false)
	if err != nil {
		t.Fatal(err)
	}
	d, err := ParseDigitalOceanSizes(dBody)
	if err != nil {
		t.Fatal(err)
	}
	cat := Catalog{Offers: append(h.Offers, d.Offers...)}
	rep := CompareEquivalents(cat, EquivalentSpec{CPUCores: 2, MemoryMiB: 2048, Architecture: "amd64"}, nil)
	if !rep.MixedCurrency {
		t.Fatal("EUR+USD should flag mixed currency")
	}
	if len(rep.Rows) < 2 {
		t.Fatalf("%+v", rep)
	}
	found := map[string]bool{}
	for _, r := range rep.Rows {
		found[r.Provider] = r.MatchQuality != "none"
	}
	if !found["hetzner"] || !found["digitalocean"] {
		t.Fatalf("matches=%v rows=%+v", found, rep.Rows)
	}
}
