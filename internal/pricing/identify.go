package pricing

import (
	"fmt"
	"strings"

	"github.com/kubepulse/kubepulse/pkg/model"
)

// NodeIdentity is cloud metadata extracted from a Kubernetes node.
// Exact catalog prices require sufficient fields; missing pieces lower confidence.
type NodeIdentity struct {
	NodeName     string            `json:"nodeName"`
	Provider     string            `json:"provider,omitempty"`
	ProviderID   string            `json:"providerID,omitempty"`
	InstanceType string            `json:"instanceType,omitempty"`
	Region       string            `json:"region,omitempty"`
	Zone         string            `json:"zone,omitempty"`
	Architecture string            `json:"architecture,omitempty"`
	Labels       map[string]string `json:"labels,omitempty"`
	Override     bool              `json:"override,omitempty"`
	Sufficient   bool              `json:"sufficient"`
	Reasons      []string          `json:"reasons,omitempty"`
}

// IdentifyOptions allows explicit overrides that never silently invent prices.
type IdentifyOptions struct {
	// Overrides maps node name -> forced identity fields.
	Overrides map[string]NodeIdentity
}

// IdentifyNode extracts cloud identity from node inventory metadata.
func IdentifyNode(n model.NodeInventory, opts IdentifyOptions) NodeIdentity {
	id := NodeIdentity{
		NodeName:     n.Name,
		ProviderID:   n.ProviderID,
		Architecture: n.Arch,
		Zone:         n.Zone,
		Region:       n.Region,
		Labels:       n.Labels,
	}
	if n.Labels != nil {
		if id.InstanceType == "" {
			id.InstanceType = firstLabel(n.Labels,
				"node.kubernetes.io/instance-type",
				"beta.kubernetes.io/instance-type",
			)
		}
		if id.Region == "" {
			id.Region = firstLabel(n.Labels,
				"topology.kubernetes.io/region",
				"failure-domain.beta.kubernetes.io/region",
			)
		}
		if id.Zone == "" {
			id.Zone = firstLabel(n.Labels,
				"topology.kubernetes.io/zone",
				"failure-domain.beta.kubernetes.io/zone",
			)
		}
		if id.Architecture == "" {
			id.Architecture = firstLabel(n.Labels, "kubernetes.io/arch", "beta.kubernetes.io/arch")
		}
		if p := firstLabel(n.Labels, "kubepulse.io/provider"); p != "" {
			id.Provider = strings.ToLower(p)
		}
		if it := firstLabel(n.Labels, "kubepulse.io/instance-type"); it != "" {
			id.InstanceType = it
		}
		if r := firstLabel(n.Labels, "kubepulse.io/region"); r != "" {
			id.Region = r
		}
	}
	if id.Provider == "" && id.ProviderID != "" {
		id.Provider, _ = parseProviderID(id.ProviderID)
	}
	if id.Region == "" && id.Zone != "" {
		// Do not invent region from zone; record that zone alone is insufficient for some providers.
		id.Reasons = append(id.Reasons, "zone present without region; region required for exact pricing on most providers")
	}

	if opts.Overrides != nil {
		if o, ok := opts.Overrides[n.Name]; ok {
			id = applyOverride(id, o)
		}
	}

	id.Sufficient = identitySufficient(id)
	if !id.Sufficient {
		if id.InstanceType == "" {
			id.Reasons = append(id.Reasons, "instance type missing; refusing to invent an exact instance price")
		}
		if id.Provider == "" && id.InstanceType == "" {
			id.Reasons = append(id.Reasons, "provider and instance type unknown")
		}
	}
	return id
}

func applyOverride(base, o NodeIdentity) NodeIdentity {
	base.Override = true
	if o.Provider != "" {
		base.Provider = strings.ToLower(o.Provider)
	}
	if o.InstanceType != "" {
		base.InstanceType = o.InstanceType
	}
	if o.Region != "" {
		base.Region = o.Region
	}
	if o.Zone != "" {
		base.Zone = o.Zone
	}
	if o.Architecture != "" {
		base.Architecture = o.Architecture
	}
	if o.ProviderID != "" {
		base.ProviderID = o.ProviderID
	}
	base.Reasons = append(base.Reasons, "explicit configuration override applied")
	return base
}

func identitySufficient(id NodeIdentity) bool {
	// Exact match needs provider + instance type. Region strengthens confidence
	// but some catalogs are region-uniform (still prefer region when present).
	return id.InstanceType != "" && (id.Provider != "" || id.Override)
}

func firstLabel(labels map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := labels[k]; v != "" {
			return v
		}
	}
	return ""
}

// parseProviderID maps Kubernetes providerID schemes to provider names.
// Examples:
//
//	hcloud://12345
//	digitalocean://123456789
//	aws:///us-east-1a/i-0abcd
//	gce://project/zone/instance
//	azure://...
func parseProviderID(providerID string) (provider string, rest string) {
	providerID = strings.TrimSpace(providerID)
	if providerID == "" {
		return "", ""
	}
	scheme, after, ok := strings.Cut(providerID, "://")
	if !ok {
		return "", providerID
	}
	scheme = strings.ToLower(scheme)
	switch scheme {
	case "hcloud", "hetzner":
		return "hetzner", after
	case "digitalocean", "do":
		return "digitalocean", after
	case "aws", "ec2":
		return "aws", after
	case "gce", "gcp":
		return "gcp", after
	case "azure", "azure://":
		return "azure", after
	case "vultr":
		return "vultr", after
	case "openstack": // often OVHcloud / others
		return "openstack", after
	default:
		return scheme, after
	}
}

// FormatIdentity returns a short human summary.
func FormatIdentity(id NodeIdentity) string {
	parts := []string{}
	if id.Provider != "" {
		parts = append(parts, id.Provider)
	}
	if id.InstanceType != "" {
		parts = append(parts, id.InstanceType)
	}
	if id.Region != "" {
		parts = append(parts, id.Region)
	}
	if len(parts) == 0 {
		return id.NodeName + " (unidentified)"
	}
	return fmt.Sprintf("%s [%s]", id.NodeName, strings.Join(parts, "/"))
}
