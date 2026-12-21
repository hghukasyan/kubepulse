package pricing

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestResolveExactMatchAndCoverage(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "testdata", "pricing", "hetzner_server_types.json"))
	if err != nil {
		t.Fatal(err)
	}
	cat, err := ParseHetznerServerTypes(body, false)
	if err != nil {
		t.Fatal(err)
	}
	nodes := []model.NodeInventory{
		{
			Name: "a", ProviderID: "hcloud://1", Region: "fsn1",
			Labels: map[string]string{
				"node.kubernetes.io/instance-type": "cpx11",
				"topology.kubernetes.io/region":    "fsn1",
			},
		},
		{
			Name: "b", ProviderID: "hcloud://2", Region: "fsn1",
			Labels: map[string]string{
				"node.kubernetes.io/instance-type": "cpx21",
				"topology.kubernetes.io/region":    "fsn1",
			},
		},
		{Name: "unknown"},
	}
	est := ResolvePrices(nodes, cat, nil, ResolveOptions{})
	if est.PricedNodes != 2 || est.PricingCoverage < 0.66 {
		t.Fatalf("%+v", est)
	}
	if est.CurrentHourly <= 0 {
		t.Fatal("current hourly")
	}
	est = ApplyRemovals(est, []string{"a"})
	if est.PotentialHourlySavings <= 0 {
		t.Fatal("expected savings")
	}
	if est.ActualRealizedSavings != 0 {
		t.Fatal("simulation must not claim realized savings")
	}
	if est.ProposedHourly >= est.CurrentHourly {
		t.Fatal("proposed should be lower")
	}
}

func TestMissingPricingCoverage(t *testing.T) {
	nodes := []model.NodeInventory{{Name: "x"}, {Name: "y"}}
	est := ResolvePrices(nodes, Catalog{}, nil, ResolveOptions{})
	if est.PricingCoverage != 0 || est.PricedNodes != 0 {
		t.Fatalf("%+v", est)
	}
}

func TestRefuseSilentRegionSubstitution(t *testing.T) {
	cat := Catalog{Offers: []Offer{
		{Provider: "hetzner", InstanceType: "cpx11", Region: "fsn1", Hourly: MoneyFromFloat(0.01), Currency: "EUR", Billing: BillingHourly, Source: SourceProviderCatalog},
		{Provider: "hetzner", InstanceType: "cpx11", Region: "nbg1", Hourly: MoneyFromFloat(0.02), Currency: "EUR", Billing: BillingHourly, Source: SourceProviderCatalog},
	}}
	nodes := []model.NodeInventory{{
		Name: "n", ProviderID: "hcloud://1",
		Labels: map[string]string{"node.kubernetes.io/instance-type": "cpx11"},
	}}
	est := ResolvePrices(nodes, cat, nil, ResolveOptions{})
	if est.PricedNodes != 0 {
		t.Fatalf("must refuse multi-region silent pick: %+v", est.NodePrices)
	}
}

func TestManualOverrideAndPrepaid(t *testing.T) {
	hourly := 0.1
	f := &File{
		Currency: "USD",
		NodePlans: map[string]NodePlan{
			"prepaid": {Hourly: &hourly, Billing: "prepaid"},
			"on-demand": {Hourly: &hourly, Billing: "hourly"},
		},
	}
	nodes := []model.NodeInventory{{Name: "prepaid"}, {Name: "on-demand"}}
	est := ResolvePrices(nodes, Catalog{}, f, ResolveOptions{})
	est = ApplyRemovals(est, []string{"prepaid", "on-demand"})
	if est.PotentialHourlySavings != MoneyFromFloat(0.1) {
		t.Fatalf("prepaid must not count; got %v", est.PotentialHourlySavings.Float())
	}
}

func TestStaleOfferTimestamp(t *testing.T) {
	o := Offer{
		Provider: "hetzner", InstanceType: "cpx11", Region: "fsn1",
		Hourly: MoneyFromFloat(0.01), Currency: "EUR", RetrievedAt: time.Now().Add(-48 * time.Hour),
	}
	if time.Since(o.RetrievedAt) < 24*time.Hour {
		t.Fatal("fixture age")
	}
}
