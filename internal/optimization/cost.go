package optimization

import (
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func costView(cluster schedule.Cluster, plan Plan, prices *pricing.File) CostView {
	return costViewResolved(cluster, plan, prices, nil, nil, pricing.ResolveOptions{})
}

func costViewResolved(cluster schedule.Cluster, plan Plan, prices *pricing.File, nodes []model.NodeInventory, catalog *pricing.Catalog, opts pricing.ResolveOptions) CostView {
	view := CostView{
		RealizedHourlySavings: 0,
		ActualRealizedSavings: 0,
		ClusterModifications:  "None",
		Notes: []string{
			"realized financial savings are never claimed by simulation",
			"reservation reduction is not the same as removable infrastructure",
		},
	}
	if prices != nil {
		view.Currency = prices.Currency
	}
	state := schedule.NewState(cluster, plan.Headroom)
	for _, n := range cluster.Nodes {
		remain := state.Remaining(n)
		if remain.CPUMillis > 0 {
			view.ReclaimableCPUMillis += remain.CPUMillis
		}
		if remain.MemoryBytes > 0 {
			view.ReclaimableMemoryBytes += remain.MemoryBytes
		}
		view.ReservationReductionCPUMillis += n.Allocatable.CPUMillis - state.Used[n.Name].CPUMillis
		view.ReservationReductionMemory += n.Allocatable.MemoryBytes - state.Used[n.Name].MemoryBytes
	}
	view.RemovableNodes = append([]string{}, plan.RemovableNodes...)
	for _, name := range plan.RemovableNodes {
		if n, ok := findNode(cluster, name); ok {
			view.RemovableCPUMillis += n.Allocatable.CPUMillis
			view.RemovableMemoryBytes += n.Allocatable.MemoryBytes
		}
	}

	if catalog != nil || prices != nil {
		inv := nodes
		if len(inv) == 0 {
			inv = nodesFromCluster(cluster)
		}
		cat := pricing.Catalog{}
		if catalog != nil {
			cat = *catalog
		}
		est := pricing.ResolvePrices(inv, cat, prices, opts)
		est = pricing.ApplyRemovals(est, plan.RemovableNodes)
		applyEstimate(&view, est)
		return view
	}

	view.Notes = append(view.Notes, "no pricing file or catalog was provided; financial estimates are omitted")
	return view
}

func applyEstimate(view *CostView, est pricing.CostEstimate) {
	view.Currency = est.Currency
	view.PricingCoverage = est.PricingCoverage
	view.PricingSource = string(est.PricingSource)
	view.SyntheticPricing = est.Synthetic
	view.ExcludedFromEstimate = append([]string{}, est.ExcludedFromEstimate...)
	view.Notes = append(view.Notes, est.BillingNotes...)
	view.ActualRealizedSavings = 0

	if est.PricedNodes == 0 {
		view.Notes = append(view.Notes, "pricing coverage is 0%; dollar figures withheld")
		return
	}

	ch, cm := est.CurrentHourly.Float(), est.CurrentMonthly.Float()
	ph, pm := est.ProposedHourly.Float(), est.ProposedMonthly.Float()
	sh, sm := est.PotentialHourlySavings.Float(), est.PotentialMonthlySave.Float()
	view.CurrentHourly = &ch
	view.CurrentMonthly = &cm
	view.ProposedHourly = &ph
	view.ProposedMonthly = &pm
	view.PotentialHourlySavings = &sh
	view.PotentialMonthlySavings = &sm
	// Backward-compatible aliases for savings.
	view.EstimatedHourlySavings = &sh
	view.EstimatedMonthlySavings = &sm

	src := "Provider catalog"
	switch est.PricingSource {
	case pricing.SourceManualFile, pricing.SourceManualOverride:
		src = "Manual configuration"
	case pricing.SourceCache:
		src = "Cached provider catalog"
	case pricing.SourceSynthetic:
		src = "Synthetic (demo)"
	case pricing.SourceProviderCatalog:
		src = "Provider catalog"
	}
	view.PricingSource = src
}

func nodesFromCluster(cluster schedule.Cluster) []model.NodeInventory {
	out := make([]model.NodeInventory, 0, len(cluster.Nodes))
	for _, n := range cluster.Nodes {
		cpu, mem := n.Allocatable.CPUMillis, n.Allocatable.MemoryBytes
		ni := model.NodeInventory{
			Name:   n.Name,
			Labels: n.Labels,
			Arch:   n.Arch,
			Zone:   n.Zone,
			Ready:  n.Ready,
			Allocatable: model.ResourceValues{
				CPUMillis:   &cpu,
				MemoryBytes: &mem,
			},
		}
		out = append(out, ni)
	}
	return out
}

func nodeHourly(name string, cluster schedule.Cluster, prices *pricing.File) (float64, bool, string) {
	if prices == nil {
		return 0, false, ""
	}
	if np, ok := prices.NodePlans[name]; ok {
		return planHourly(name, np)
	}
	node, _ := findNode(cluster, name)
	if node.Labels != nil {
		if it := node.Labels["node.kubernetes.io/instance-type"]; it != "" {
			if np, ok := prices.InstanceTypes[it]; ok {
				return planHourly(name, np)
			}
		}
	}
	rate := prices.Default
	if r, ok := prices.Nodes[name]; ok {
		rate = &r
	}
	if rate == nil {
		return 0, false, "no price for node " + name
	}
	return pricing.Hourly(*rate, node.Allocatable.CPUMillis, node.Allocatable.MemoryBytes), true, ""
}

func planHourly(name string, np pricing.NodePlan) (float64, bool, string) {
	billing := np.Billing
	if billing == "" {
		billing = "hourly"
	}
	switch billing {
	case "prepaid":
		return 0, true, "node " + name + " is prepaid; deleting it does not immediately save money"
	case "monthly", "dedicated":
		if np.Monthly != nil {
			return *np.Monthly / 730, np.Removable == nil || *np.Removable, "node " + name + " uses " + billing + " billing; savings apply only if the plan can actually be cancelled"
		}
	case "spot":
		if np.Hourly != nil {
			return *np.Hourly, true, "node " + name + " is spot capacity; estimated savings are interruptible"
		}
	}
	if np.Hourly != nil {
		return *np.Hourly, np.Removable == nil || *np.Removable, ""
	}
	if np.Monthly != nil {
		return *np.Monthly / 730, true, ""
	}
	return 0, false, "node " + name + " has no usable price"
}

func nodePrices(cluster schedule.Cluster, prices *pricing.File) map[string]float64 {
	out := map[string]float64{}
	if prices == nil {
		return out
	}
	for _, n := range cluster.Nodes {
		if h, ok, _ := nodeHourly(n.Name, cluster, prices); ok {
			out[n.Name] = h
		}
	}
	return out
}

