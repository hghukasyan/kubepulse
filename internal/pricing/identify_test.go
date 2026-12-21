package pricing

import (
	"testing"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestIdentifyHetznerProviderID(t *testing.T) {
	n := model.NodeInventory{
		Name:       "worker-1",
		ProviderID: "hcloud://12345",
		Arch:       "amd64",
		Region:     "fsn1",
		Labels: map[string]string{
			"node.kubernetes.io/instance-type": "cpx21",
			"topology.kubernetes.io/region":    "fsn1",
			"topology.kubernetes.io/zone":      "fsn1-dc14",
			"kubernetes.io/arch":               "amd64",
		},
	}
	id := IdentifyNode(n, IdentifyOptions{})
	if id.Provider != "hetzner" || id.InstanceType != "cpx21" || !id.Sufficient {
		t.Fatalf("%+v", id)
	}
}

func TestIdentifyRefusesInsufficientMetadata(t *testing.T) {
	n := model.NodeInventory{Name: "bare", Labels: map[string]string{"kubernetes.io/hostname": "bare"}}
	id := IdentifyNode(n, IdentifyOptions{})
	if id.Sufficient {
		t.Fatal("must not claim sufficiency without instance type")
	}
	if len(id.Reasons) == 0 {
		t.Fatal("expected reasons")
	}
}

func TestIdentifyOverride(t *testing.T) {
	n := model.NodeInventory{Name: "n1"}
	id := IdentifyNode(n, IdentifyOptions{Overrides: map[string]NodeIdentity{
		"n1": {Provider: "digitalocean", InstanceType: "s-2vcpu-4gb", Region: "nyc1"},
	}})
	if !id.Sufficient || id.Provider != "digitalocean" || !id.Override {
		t.Fatalf("%+v", id)
	}
}

func TestParseProviderID(t *testing.T) {
	cases := map[string]string{
		"hcloud://1":                    "hetzner",
		"digitalocean://99":             "digitalocean",
		"aws:///us-east-1a/i-abc":       "aws",
		"gce://proj/zone/inst":          "gcp",
		"azure://subscriptions/x/y":     "azure",
	}
	for in, want := range cases {
		got, _ := parseProviderID(in)
		if got != want {
			t.Fatalf("%s: got %s want %s", in, got, want)
		}
	}
}
